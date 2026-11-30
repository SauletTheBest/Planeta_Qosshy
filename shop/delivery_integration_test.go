//go:build integration

package shop

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"planeta_qosshy/events"
	"planeta_qosshy/models"
	"planeta_qosshy/money"
	"planeta_qosshy/payments"
)

// pickup is the delivery the older tests use: free, so their totals stay the same.
var pickup = Delivery{Method: models.DeliveryPickup, Name: "Test Buyer", Phone: "+77011234567"}

func courierTo(address string) Delivery {
	return Delivery{Method: models.DeliveryCourier, Name: "Алия", Phone: "8 701 123 45 67",
		City: "Алматы", Address: address, Comment: "домофон 5"}
}

// Courier below the free threshold: the fee is part of the total the bank will charge,
// and the address goes to the order AND to the Kafka event.
func TestCourierDeliveryIsSavedAndCharged(t *testing.T) {
	db := testDB(t)
	defer func(fee, free money.Tiyn) { CourierFee, FreeDeliveryFrom = fee, free }(CourierFee, FreeDeliveryFrom)
	CourierFee, FreeDeliveryFrom = money.FromTenge(1500), money.FromTenge(30000)

	alice := newUser(t, db, "alice")
	item := newProduct(t, db, "Hoodie", 12000_00, map[string]int{"M": 2})
	order, err := PlaceOrder(db, alice.ID, item, "M", courierTo("ул. Абая, 10, кв. 5"), time.Now())
	if err != nil {
		t.Fatal(err)
	}

	var got models.Order
	db.First(&got, order.ID)
	if got.TotalTiyn != 13500_00 || got.DeliveryFeeTiyn != 1500_00 || got.ItemsTotal() != 12000_00 {
		t.Fatalf("total %s, fee %s, goods %s", got.TotalTiyn, got.DeliveryFeeTiyn, got.ItemsTotal())
	}
	if got.DeliveryMethod != models.DeliveryCourier || got.Phone != "+77011234567" ||
		got.City != "Алматы" || got.Address != "ул. Абая, 10, кв. 5" || got.RecipientName != "Алия" {
		t.Fatalf("delivery not saved as typed (normalized): %+v", got)
	}

	// Pay it — for the full amount, delivery included — to get the "paid" event.
	pid := "pay_delivery"
	p := models.Payment{OrderID: order.ID, AmountTiyn: got.TotalTiyn, Method: "card",
		Provider: "qosshypay", Status: models.PaymentPending, ProviderPaymentID: &pid}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	if err := ApplyPaymentEvent(db, payments.Event{Type: payments.EventSucceeded, PaymentID: pid,
		MerchantReference: fmt.Sprint(p.ID), AmountTiyn: int64(p.AmountTiyn), Currency: "KZT"}, time.Now()); err != nil {
		t.Fatal(err)
	}

	var payload string
	if err := db.Raw("SELECT payload::text FROM outbox_events WHERE msg_key = ? ORDER BY id DESC LIMIT 1",
		fmt.Sprint(order.ID)).Scan(&payload).Error; err != nil { // msg_key is TEXT: compare with a string
		t.Fatal(err)
	}
	var ev events.OrderEvent
	if err := json.Unmarshal([]byte(payload), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.Delivery == nil || ev.Delivery.Address != "ул. Абая, 10, кв. 5" || ev.Delivery.FeeTiyn != 1500_00 ||
		ev.Delivery.Phone != "+77011234567" || ev.TotalTiyn != 13500_00 {
		t.Fatalf("the Kafka event must carry the delivery: %+v / %+v", ev, ev.Delivery)
	}
}

// From the threshold up delivery is free; pickup stores the pickup point of that day.
func TestFreeDeliveryAndPickupPoint(t *testing.T) {
	db := testDB(t)
	defer func(free money.Tiyn, point string) { FreeDeliveryFrom, PickupPoint = free, point }(FreeDeliveryFrom, PickupPoint)
	FreeDeliveryFrom, PickupPoint = money.FromTenge(30000), "Алматы, Достык 5"

	alice := newUser(t, db, "alice")
	coat := newProduct(t, db, "Coat", 20000_00, map[string]int{"L": 1})
	boots := newProduct(t, db, "Boots", 10000_00, map[string]int{"42": 1})
	for _, it := range []models.Clothes{coat, boots} {
		size := "L"
		if it.Title == "Boots" {
			size = "42"
		}
		if err := AddToCart(db, alice.ID, it.ID, size, 1); err != nil {
			t.Fatal(err)
		}
	}
	order, err := CheckoutCart(db, alice.ID, courierTo("пр. Достык, 1"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if order.TotalTiyn != 30000_00 || order.DeliveryFeeTiyn != 0 {
		t.Fatalf("30 000 ₸ of goods: delivery must be free, got total %s fee %s", order.TotalTiyn, order.DeliveryFeeTiyn)
	}

	bob := newUser(t, db, "bob")
	hat := newProduct(t, db, "Hat", 3000_00, map[string]int{"S": 1})
	o2, err := PlaceOrder(db, bob.ID, hat, "S", pickup, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if o2.Address != "Алматы, Достык 5" || o2.City != "" || o2.DeliveryFeeTiyn != 0 {
		t.Fatalf("pickup: the point is copied into the order: %+v", o2)
	}
	PickupPoint = "the point moved"
	var again models.Order
	db.First(&again, o2.ID)
	if again.Address != "Алматы, Достык 5" {
		t.Fatal("an old order must keep the point it was placed with")
	}
}

// A bad form is refused BEFORE anything is reserved; the database refuses it even if the
// application is bypassed.
func TestBadDeliveryIsRefusedEverywhere(t *testing.T) {
	db := testDB(t)
	alice := newUser(t, db, "alice")
	item := newProduct(t, db, "Scarf", 4000_00, map[string]int{"One size": 1})

	_, err := PlaceOrder(db, alice.ID, item, "One size", courierTo(""), time.Now())
	if !errors.Is(err, ErrBadDelivery) {
		t.Fatalf("courier without an address: want ErrBadDelivery, got %v", err)
	}
	if s := stockOf(t, db, item.ID, "One size"); s != 1 {
		t.Fatalf("nothing may be reserved for a refused order, stock %d", s)
	}

	order, _ := PlaceOrder(db, alice.ID, item, "One size", courierTo("ул. Абая, 10"), time.Now())
	for name, sql := range map[string]string{
		"courier without an address": "UPDATE orders SET address = '' WHERE id = ?",
		"unknown method":             "UPDATE orders SET delivery_method = 'drone' WHERE id = ?",
		"no phone":                   "UPDATE orders SET phone = '' WHERE id = ?",
		"negative fee":               "UPDATE orders SET delivery_fee_tiyn = -1 WHERE id = ?",
	} {
		if err := db.Exec(sql, order.ID).Error; err == nil {
			t.Errorf("%s: the database CHECK must refuse it", name)
		}
	}
}

// The next checkout form is filled from the last order; a pickup point is not an address.
func TestLastDeliveryFillsTheNextForm(t *testing.T) {
	db := testDB(t)
	alice := newUser(t, db, "alice")
	if _, ok := LastDelivery(db, alice.ID); ok {
		t.Fatal("no orders yet: nothing to fill in")
	}
	item := newProduct(t, db, "Socks", 1000_00, map[string]int{"One size": 5})
	PlaceOrder(db, alice.ID, item, "One size", courierTo("ул. Абая, 10"), time.Now())
	d, ok := LastDelivery(db, alice.ID)
	if !ok || d.Address != "ул. Абая, 10" || d.Phone != "+77011234567" || d.Method != models.DeliveryCourier {
		t.Fatalf("got %+v", d)
	}
	PlaceOrder(db, alice.ID, item, "One size", pickup, time.Now())
	if d, _ := LastDelivery(db, alice.ID); d.Method != models.DeliveryPickup || d.Address != "" {
		t.Fatalf("after a pickup order the address field starts empty: %+v", d)
	}
}
