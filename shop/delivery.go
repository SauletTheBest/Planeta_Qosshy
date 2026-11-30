package shop

import (
	"strings"
	"unicode/utf8"

	"planeta_qosshy/models"
	"planeta_qosshy/money"
	"planeta_qosshy/util"

	"gorm.io/gorm"
)

// Delivery settings. Placeholders until the shop has real ones: change them in .env
// (DELIVERY_FEE, FREE_DELIVERY_FROM, PICKUP_POINT), see MustConfigure.
var (
	// CourierFee is what courier delivery costs when the order is below FreeDeliveryFrom.
	CourierFee = money.FromTenge(1500)
	// FreeDeliveryFrom: orders with goods for at least this much are delivered for free.
	// 0 = courier delivery is never free.
	FreeDeliveryFrom = money.FromTenge(30000)
	// PickupPoint is where "самовывоз" orders are collected.
	PickupPoint = "г. Алматы, пункт выдачи Planeta Qosshy (адрес задаётся в PICKUP_POINT)"
)

// DeliveryFee is the delivery price for goods worth itemsTotal.
func DeliveryFee(m models.DeliveryMethod, itemsTotal money.Tiyn) money.Tiyn {
	if m != models.DeliveryCourier {
		return 0
	}
	if FreeDeliveryFrom > 0 && itemsTotal >= FreeDeliveryFrom {
		return 0
	}
	return CourierFee
}

// Delivery is the checkout form: how and where the customer gets the order.
type Delivery struct {
	Method  models.DeliveryMethod
	Name    string
	Phone   string
	City    string
	Address string
	Comment string
}

// DeliveryErrors maps a form field ("phone", "address"…) to what is wrong with it,
// so the page can show each message next to its field.
type DeliveryErrors map[string]string

// Check tidies the form (spaces, phone format) and returns what is wrong, or nil.
// The page shows the tidied values back, so "8 701 123 45 67" becomes "+7 701 123 45 67".
func (d *Delivery) Check() DeliveryErrors {
	errs := DeliveryErrors{}
	d.Name = oneLine(d.Name)
	d.City = oneLine(d.City)
	d.Address = oneLine(d.Address)
	d.Comment = strings.TrimSpace(d.Comment)

	switch d.Method {
	case models.DeliveryCourier, models.DeliveryPickup:
	default:
		errs["method"] = "Выберите, как получить заказ."
	}
	if n := utf8.RuneCountInString(d.Name); n < 2 || n > 100 {
		errs["name"] = "Укажите имя получателя."
	}
	if p, ok := util.NormalizePhoneKZ(d.Phone); ok {
		d.Phone = p
	} else {
		errs["phone"] = "Телефон в формате +7 7XX XXX XX XX."
	}
	if d.Method == models.DeliveryCourier {
		if n := utf8.RuneCountInString(d.City); n < 2 || n > 60 {
			errs["city"] = "Укажите город."
		}
		if n := utf8.RuneCountInString(d.Address); n < 5 || n > 200 {
			errs["address"] = "Укажите улицу, дом и квартиру."
		}
	} else {
		// Pickup: no courier address. The point is copied into the order (a snapshot),
		// so changing PICKUP_POINT later doesn't rewrite old orders.
		d.City, d.Address = "", ""
	}
	if utf8.RuneCountInString(d.Comment) > 300 {
		errs["comment"] = "Комментарий — не больше 300 символов."
	}
	if len(errs) == 0 {
		return nil
	}
	return errs
}

// apply copies the delivery into a new order and adds its price to the total.
// Called by placeOrder after the goods total is known.
func (d Delivery) apply(o *models.Order) {
	o.DeliveryMethod = d.Method
	o.RecipientName = d.Name
	o.Phone = d.Phone
	o.City = d.City
	o.Address = d.Address
	if d.Method == models.DeliveryPickup {
		o.Address = PickupPoint
	}
	o.DeliveryComment = d.Comment
	o.DeliveryFeeTiyn = DeliveryFee(d.Method, o.TotalTiyn)
	o.TotalTiyn += o.DeliveryFeeTiyn
}

// LastDelivery fills the checkout form from the customer's latest order, so a returning
// customer doesn't type the address again. ok=false: no order with delivery yet.
func LastDelivery(db *gorm.DB, userID uint) (Delivery, bool) {
	var o models.Order
	err := db.Select("delivery_method, recipient_name, phone, city, address, delivery_comment").
		Where("user_id = ? AND delivery_method <> ''", userID).
		Order("id DESC").First(&o).Error
	if err != nil { // no such order (or the DB hiccuped): the form just starts empty
		return Delivery{}, false
	}
	d := Delivery{Method: o.DeliveryMethod, Name: o.RecipientName, Phone: o.Phone, City: o.City, Address: o.Address}
	if d.Method == models.DeliveryPickup {
		d.Address = "" // that was the pickup point, not the customer's address
	}
	return d, true
}

// oneLine trims and squeezes inner spaces and line breaks: "  ул.   Абая\n 10 " → "ул. Абая 10".
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
