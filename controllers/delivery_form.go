package controllers

import (
	"planeta_qosshy/database"
	"planeta_qosshy/models"
	"planeta_qosshy/money"
	"planeta_qosshy/shop"

	"github.com/gin-gonic/gin"
)

// The delivery form is the same on both checkout pages: "buy now" (payment.html) and the
// cart (cart_checkout.html). Its HTML is {{define "delivery_form"}} in _delivery_form.html.

// kzCities are suggestions for the city field (the customer can still type any city).
var kzCities = []string{
	"Алматы", "Астана", "Шымкент", "Караганда", "Актобе", "Тараз", "Павлодар",
	"Усть-Каменогорск", "Семей", "Атырау", "Костанай", "Кызылорда", "Уральск",
	"Петропавловск", "Актау", "Туркестан", "Талдыкорган", "Кокшетау",
}

// deliveryFromForm reads the delivery fields of a submitted checkout form.
func deliveryFromForm(c *gin.Context) shop.Delivery {
	return shop.Delivery{
		Method:  models.DeliveryMethod(c.PostForm("delivery_method")),
		Name:    c.PostForm("recipient_name"),
		Phone:   c.PostForm("phone"),
		City:    c.PostForm("city"),
		Address: c.PostForm("address"),
		Comment: c.PostForm("delivery_comment"),
	}
}

// deliveryDefaults fills a fresh form: the customer's last delivery (a returning customer
// doesn't retype the address), or courier + their user name for a first order.
func deliveryDefaults(c *gin.Context) shop.Delivery {
	if d, ok := shop.LastDelivery(database.DB, c.GetUint("userID")); ok {
		return d
	}
	return shop.Delivery{Method: models.DeliveryCourier, Name: c.GetString("username")}
}

// withDeliveryForm adds what the delivery_form / delivery_totals templates need to data.
// itemsTotal decides the courier price (free from FREE_DELIVERY_FROM).
func withDeliveryForm(data gin.H, d shop.Delivery, errs shop.DeliveryErrors, itemsTotal money.Tiyn) gin.H {
	if errs == nil {
		errs = shop.DeliveryErrors{} // the template reads .errs.phone etc.; an empty map is fine
	}
	fee := shop.DeliveryFee(d.Method, itemsTotal)
	data["d"] = d
	data["errs"] = errs
	data["itemsTotal"] = itemsTotal
	data["courierFee"] = shop.DeliveryFee(models.DeliveryCourier, itemsTotal)
	data["freeFrom"] = shop.FreeDeliveryFrom
	data["pickupPoint"] = shop.PickupPoint
	data["fee"] = fee
	data["grandTotal"] = itemsTotal + fee
	data["cities"] = kzCities
	return data
}
