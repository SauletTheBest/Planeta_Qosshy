package shop

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"planeta_qosshy/models"
	"planeta_qosshy/money"
	"planeta_qosshy/payments"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrOutOfStock      = errors.New("out of stock")
	ErrNotPayable      = errors.New("the order can't be paid anymore")
	ErrPaymentStarting = errors.New("a payment for this order is being started right now")
)

// OutOfStockError says WHICH item ran out and how many are left, so the cart page can
// say "Худи (M): осталось 1" instead of a vague "something is out of stock".
// errors.Is(err, ErrOutOfStock) still works thanks to the Is method.
type OutOfStockError struct {
	Title string
	Size  string
	Left  int
}

func (e *OutOfStockError) Error() string {
	return fmt.Sprintf("out of stock: %s (%s), %d left", e.Title, e.Size, e.Left)
}
func (e *OutOfStockError) Is(target error) bool { return target == ErrOutOfStock }

// startingTimeout: a pending attempt without a bank page younger than this is assumed to be
// another request still talking to the bank; an older one is treated as abandoned.
const startingTimeout = 30 * time.Second

// PlaceOrder reserves one unit of the chosen size and creates a pending order that holds it
// until ExpiresAt ("buy now" on the product page). Nothing is paid yet: that happens at the
// bank (StartPayment).
func PlaceOrder(db *gorm.DB, userID uint, item models.Clothes, size string, d Delivery, now time.Time) (models.Order, error) {
	items := []models.OrderItem{{
		ClothesID:     &item.ID,
		Title:         item.Title,
		Size:          size,
		UnitPriceTiyn: item.PriceTiyn,
		Quantity:      1,
	}}
	var order models.Order
	err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		order, err = placeOrder(tx, userID, items, d, now)
		return err
	})
	return order, err
}

// ErrBadDelivery: the delivery form was not checked (or failed the check) before ordering.
var ErrBadDelivery = errors.New("delivery details are missing or invalid")

// placeOrder reserves every line and creates the pending order, inside the caller's
// transaction. If one line is out of stock the caller's transaction rolls back, so the
// lines reserved before it are released too: all or nothing.
func placeOrder(tx *gorm.DB, userID uint, items []models.OrderItem, d Delivery, now time.Time) (models.Order, error) {
	// The page has already checked the form to show messages next to the fields; checking
	// again here means no other caller (a test, a future API) can skip it.
	if d.Check() != nil {
		return models.Order{}, ErrBadDelivery
	}
	var total money.Tiyn
	for _, it := range items {
		total += it.LineTotal()
	}
	expires := now.Add(ReservationTTL)
	order := models.Order{
		UserID:    userID,
		Status:    models.OrderPending,
		TotalTiyn: total,
		ExpiresAt: &expires,
		Items:     items,
	}
	d.apply(&order) // address, phone… and the delivery price added to TotalTiyn
	if err := reserveItems(tx, order.Items); err != nil {
		return models.Order{}, err
	}
	if err := tx.Create(&order).Error; err != nil { // the order, then its items
		return models.Order{}, err
	}
	return order, nil
}

// StartPayment returns the bank page where the buyer pays the order. An attempt that is
// already open is reused, so pressing "pay" twice doesn't create two bank sessions.
func StartPayment(ctx context.Context, db *gorm.DB, orderID uint, customerEmail string, now time.Time) (string, error) {
	var order models.Order
	var payment models.Payment

	err := db.Transaction(func(tx *gorm.DB) error {
		// FOR UPDATE: two "pay" clicks for the same order queue up here instead of racing.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, orderID).Error; err != nil {
			return err
		}
		if order.Status != models.OrderPending || order.ExpiresAt == nil || !now.Before(*order.ExpiresAt) {
			return ErrNotPayable
		}

		var open models.Payment
		err := tx.Where("order_id = ? AND status = ?", order.ID, models.PaymentPending).First(&open).Error
		switch {
		case err == nil && open.PaymentURL != "":
			payment = open
			return nil
		case err == nil && now.Sub(open.CreatedAt) < startingTimeout:
			return ErrPaymentStarting
		case err == nil:
			// An attempt that never got a bank page: the call failed or the process died.
			if err := tx.Model(&open).Updates(map[string]any{
				"status": models.PaymentFailed, "failure_reason": "not_started"}).Error; err != nil {
				return err
			}
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}

		payment = models.Payment{
			OrderID:    order.ID,
			AmountTiyn: order.TotalTiyn,
			Method:     "card",
			Provider:   "qosshypay",
			Status:     models.PaymentPending,
		}
		return tx.Create(&payment).Error
	})
	if err != nil {
		return "", err
	}
	if payment.PaymentURL != "" {
		return payment.PaymentURL, nil
	}

	// The bank is called OUTSIDE the transaction: keeping the order row locked while
	// waiting for the network would block every other request that touches this order.
	resp, err := payments.CreatePayment(ctx, payments.CreateRequest{
		AmountTiyn:        int64(payment.AmountTiyn),
		Currency:          "KZT",
		Description:       fmt.Sprintf("Planeta Qosshy, заказ №%d", order.ID),
		MerchantReference: strconv.FormatUint(uint64(payment.ID), 10),
		CustomerEmail:     customerEmail,
		ReturnURL:         fmt.Sprintf("%s/orders/%d/result", PublicURL, order.ID),
		ExpiresAt:         *order.ExpiresAt,
	}, fmt.Sprintf("payment-%d", payment.ID))
	if err != nil {
		db.Model(&models.Payment{}).
			Where("id = ? AND status = ?", payment.ID, models.PaymentPending).
			Updates(map[string]any{"status": models.PaymentFailed, "failure_reason": "provider_unavailable"})
		return "", err
	}

	if err := db.Model(&models.Payment{}).Where("id = ?", payment.ID).Updates(map[string]any{
		"provider_payment_id": resp.PaymentID,
		"payment_url":         resp.PaymentURL,
	}).Error; err != nil {
		return "", err
	}
	return resp.PaymentURL, nil
}

// reserveItems takes the items out of stock: one atomic UPDATE per size, so two buyers
// can't both get the last unit. The DB trigger then updates clothes.stock.
func reserveItems(tx *gorm.DB, items []models.OrderItem) error {
	for _, it := range items {
		if it.ClothesID == nil {
			return ErrOutOfStock // the product was deleted
		}
		res := tx.Model(&models.ClothesVariant{}).
			Where("clothes_id = ? AND size = ? AND stock >= ?", *it.ClothesID, it.Size, it.Quantity).
			Update("stock", gorm.Expr("stock - ?", it.Quantity))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			// Read what is left, so the message can be precise (0 if the size is gone).
			var left []int
			tx.Model(&models.ClothesVariant{}).
				Where("clothes_id = ? AND size = ?", *it.ClothesID, it.Size).Pluck("stock", &left)
			e := &OutOfStockError{Title: it.Title, Size: it.Size}
			if len(left) > 0 {
				e.Left = left[0]
			}
			return e
		}
	}
	return nil
}

// releaseItems puts reserved items back on sale. A size the admin deleted meanwhile is skipped.
func releaseItems(tx *gorm.DB, items []models.OrderItem) error {
	for _, it := range items {
		if it.ClothesID == nil {
			continue
		}
		if err := tx.Model(&models.ClothesVariant{}).
			Where("clothes_id = ? AND size = ?", *it.ClothesID, it.Size).
			Update("stock", gorm.Expr("stock + ?", it.Quantity)).Error; err != nil {
			return err
		}
	}
	return nil
}
