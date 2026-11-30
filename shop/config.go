// Package shop holds the order and payment rules, separate from HTTP: controllers read the
// request and render pages, shop decides what happens to orders, stock and payments.
package shop

import (
	"log"
	"os"
	"strings"
	"time"
	_ "time/tzdata" // time zone data inside the binary: Windows and slim Docker images may lack it

	"planeta_qosshy/money"
)

var (
	// ReservationTTL is how long a pending order holds its items for the buyer to pay.
	ReservationTTL = 15 * time.Minute
	// ExpiryGrace is extra time before an unpaid order is cancelled, so a payment completed
	// in the last second still has time to arrive as a webhook.
	ExpiryGrace = time.Minute
	// ExpiryInterval is how often expired orders are looked for.
	ExpiryInterval = time.Minute
	// PublicURL is how buyers' browsers reach the shop (the bank sends them back here).
	PublicURL = "http://localhost:8080"
	// Location decides where "today" starts in the admin statistics. The server (or Docker)
	// usually runs in UTC, where a Kazakhstan day starts at 19:00 the evening before.
	Location = time.UTC
)

func MustConfigure() {
	tz := os.Getenv("SHOP_TIMEZONE")
	if tz == "" {
		tz = "Asia/Almaty"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		log.Fatalf("SHOP_TIMEZONE %q: %v", tz, err)
	}
	Location = loc

	ReservationTTL = durationEnv("ORDER_RESERVATION_TTL", ReservationTTL)
	ExpiryGrace = durationEnv("ORDER_EXPIRY_GRACE", ExpiryGrace)
	ExpiryInterval = durationEnv("ORDER_EXPIRY_INTERVAL", ExpiryInterval)
	if v := os.Getenv("PUBLIC_URL"); v != "" {
		PublicURL = strings.TrimRight(v, "/")
	} else if v := os.Getenv("VERIFICATION_ADDRESS"); v != "" {
		PublicURL = strings.TrimRight(v, "/")
	}

	CourierFee = tengeEnv("DELIVERY_FEE", CourierFee)
	FreeDeliveryFrom = tengeEnv("FREE_DELIVERY_FROM", FreeDeliveryFrom)
	if v := strings.TrimSpace(os.Getenv("PICKUP_POINT")); v != "" {
		PickupPoint = v
	}
}

// tengeEnv reads an amount in tenge like "1500" or "1 500" (0 is allowed).
func tengeEnv(key string, fallback money.Tiyn) money.Tiyn {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	t, err := money.ParseTenge(v)
	if err != nil {
		log.Fatalf("%s must be an amount in tenge like 1500, got %q", key, v)
	}
	return t
}

// durationEnv reads values like "15m" or "30s".
func durationEnv(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		log.Fatalf("%s must be a positive duration like 15m or 30s, got %q", key, v)
	}
	return d
}
