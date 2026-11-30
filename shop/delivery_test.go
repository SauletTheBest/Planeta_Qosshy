package shop

import (
	"strings"
	"testing"

	"planeta_qosshy/models"
	"planeta_qosshy/money"
)

func courier() Delivery {
	return Delivery{Method: models.DeliveryCourier, Name: " Алия  Сериккызы ", Phone: "8 (701) 123-45-67",
		City: " Алматы ", Address: "ул. Абая,\n 10, кв. 5", Comment: "  домофон 5  "}
}

func TestDeliveryCheckTidiesTheForm(t *testing.T) {
	d := courier()
	if errs := d.Check(); errs != nil {
		t.Fatalf("a good form: %v", errs)
	}
	want := Delivery{Method: models.DeliveryCourier, Name: "Алия Сериккызы", Phone: "+77011234567",
		City: "Алматы", Address: "ул. Абая, 10, кв. 5", Comment: "домофон 5"}
	if d != want {
		t.Fatalf("got %+v\nwant %+v", d, want)
	}
}

func TestDeliveryCheckFindsEveryMistake(t *testing.T) {
	d := Delivery{Method: "drone", Name: "A", Phone: "+7 916 123 45 67", Comment: strings.Repeat("я", 301)}
	errs := d.Check()
	for _, field := range []string{"method", "name", "phone", "comment"} {
		if errs[field] == "" {
			t.Errorf("no message for %q (%v)", field, errs)
		}
	}

	noAddress := courier()
	noAddress.City, noAddress.Address = "", "  "
	errs = noAddress.Check()
	if errs["city"] == "" || errs["address"] == "" {
		t.Fatalf("courier without an address must be refused: %v", errs)
	}
}

func TestPickupNeedsNoAddress(t *testing.T) {
	d := courier()
	d.Method = models.DeliveryPickup
	if errs := d.Check(); errs != nil {
		t.Fatal(errs)
	}
	if d.City != "" || d.Address != "" {
		t.Fatalf("pickup keeps no courier address: %+v", d)
	}
}

func TestDeliveryFee(t *testing.T) {
	defer func(fee, free money.Tiyn) { CourierFee, FreeDeliveryFrom = fee, free }(CourierFee, FreeDeliveryFrom)
	CourierFee, FreeDeliveryFrom = money.FromTenge(1500), money.FromTenge(30000)

	cases := []struct {
		m     models.DeliveryMethod
		goods money.Tiyn
		want  money.Tiyn
	}{
		{models.DeliveryCourier, money.FromTenge(29999), money.FromTenge(1500)},
		{models.DeliveryCourier, money.FromTenge(30000), 0}, // "от 30 000" includes 30 000
		{models.DeliveryPickup, money.FromTenge(100), 0},
	}
	for _, c := range cases {
		if got := DeliveryFee(c.m, c.goods); got != c.want {
			t.Errorf("%s for %s: %s, want %s", c.m, c.goods, got, c.want)
		}
	}
	FreeDeliveryFrom = 0 // never free
	if got := DeliveryFee(models.DeliveryCourier, money.FromTenge(1_000_000)); got != CourierFee {
		t.Errorf("FREE_DELIVERY_FROM=0 must mean 'never free', got %s", got)
	}
}
