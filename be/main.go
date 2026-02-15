// Xendit Payment Gateway - Backend (Gin + GORM + PostgreSQL)
// Docs: https://docs.xendit.co/apidocs/create-payment-request
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const xenditBaseURL = "https://api.xendit.co"
const xenditAPIVersion = "2024-11-11"

// Product model for dummy products
type Product struct {
	ID          uint    `gorm:"primaryKey" json:"id"`
	Name        string  `gorm:"not null" json:"name"`
	Description string  `json:"description"`
	Price       float64 `gorm:"not null" json:"price"`
	ImageURL    string  `json:"image_url"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Payment model (tanpa webhook: status diambil manual via GET payment request)
type Payment struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	ReferenceID      string    `gorm:"uniqueIndex;not null" json:"reference_id"`
	PaymentRequestID string    `gorm:"index" json:"payment_request_id"`
	ChannelCode      string    `gorm:"not null" json:"channel_code"`
	Type             string    `gorm:"not null" json:"type"`
	Country          string    `gorm:"not null;default:ID" json:"country"`
	Currency         string    `gorm:"not null" json:"currency"`
	Amount           float64   `gorm:"not null;default:0" json:"amount"`
	RequestAmount    float64   `gorm:"column:request_amount;not null;default:0" json:"-"` // legacy column, sama dengan Amount
	Status           string    `json:"status"`
	Description      string    `json:"description"` // deskripsi / barang
	CheckoutURL      string    `json:"checkout_url"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Xendit create payment request body (flexible for all types)
type XenditPaymentRequest struct {
	ReferenceID      string                 `json:"reference_id"`
	Type             string                 `json:"type"`
	Country          string                 `json:"country"`
	Currency         string                 `json:"currency"`
	RequestAmount    float64                `json:"request_amount"`
	CaptureMethod    string                 `json:"capture_method,omitempty"`
	ChannelCode      string                 `json:"channel_code,omitempty"`
	ChannelProperties map[string]interface{} `json:"channel_properties,omitempty"`
	Description      string                 `json:"description,omitempty"`
	Metadata         map[string]interface{} `json:"metadata,omitempty"`
	PaymentTokenID   string                 `json:"payment_token_id,omitempty"`
	Customer         map[string]interface{} `json:"customer,omitempty"`
	CustomerID       string                 `json:"customer_id,omitempty"`
}

var db *gorm.DB

func main() {
	_ = godotenv.Load()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=xendit port=5432 sslmode=disable"
	}
	var err error
	db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("DB connect: %v", err)
	}
	// Migrasi aman: tambah kolom amount dengan DEFAULT 0 agar baris lama tidak NULL (PostgreSQL)
	if err := db.Exec(`ALTER TABLE payments ADD COLUMN IF NOT EXISTS amount decimal NOT NULL DEFAULT 0`).Error; err != nil {
		// Abaikan jika tabel belum ada (akan dibuat oleh AutoMigrate)
	}
	if err := db.AutoMigrate(&Product{}, &Payment{}); err != nil {
		log.Fatalf("Migrate: %v", err)
	}
	// Isi amount dari request_amount jika kolom lama masih ada (satu kali)
	db.Exec(`UPDATE payments SET amount = request_amount WHERE amount = 0 AND request_amount IS NOT NULL`)
	seedProducts()

	r := gin.Default()
	r.Use(gin.Logger(), gin.Recovery())
	// Static: style.css, app.js, checkout.js (path relatif ke CWD, di Docker = /app)
	r.Static("/static", "./fe/static")
	t := template.Must(template.New("").Funcs(template.FuncMap{
		"formatPrice": func(f float64) string { return fmt.Sprintf("%.0f", f) },
		"formatTime":  func(t time.Time) string { return t.Format("02 Jan 2006 15:04") },
	}).ParseGlob("fe/templates/*"))
	r.SetHTMLTemplate(t)

	// API
	api := r.Group("/api")
	{
		api.GET("/products", listProducts)
		api.GET("/products/:id", getProduct)
		// Hosted Checkout (Payment Link v2) → redirect ke checkout.xendit.co
		api.POST("/checkout", createCheckout)
		api.GET("/status/:reference_id", checkStatus)
		// Payment Request v3 (per-channel, opsional)
		api.POST("/payment/create", createPayment)
		api.GET("/payment/:reference_id", getPaymentStatus)
		api.GET("/payment/check/:reference_id", checkPaymentStatus)
		api.GET("/payments", listPayments)
		api.GET("/payment-methods", listPaymentMethods)
	}
	// Tanpa webhook: status diambil manual via GET /api/payment/check/:reference_id
	// Frontend pages
	r.GET("/", indexPage)
	r.GET("/checkout", checkoutPage)
	r.GET("/history", historyPage)
	r.GET("/payment/:reference_id", paymentStatusPage)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := "0.0.0.0:" + port
	log.Printf("Server running on %s (BASE_URL=%s)", addr, os.Getenv("BASE_URL"))
	if err := r.Run(addr); err != nil {
		log.Fatal(err)
	}
}

func seedProducts() {
	var count int64
	db.Model(&Product{}).Count(&count)
	if count > 0 {
		return
	}
	products := []Product{
		{Name: "Premium Headphones", Description: "Noise cancelling wireless", Price: 299000, ImageURL: "https://picsum.photos/200?random=1"},
		{Name: "Smart Watch", Description: "Health & fitness tracker", Price: 899000, ImageURL: "https://picsum.photos/200?random=2"},
		{Name: "Wireless Keyboard", Description: "Mechanical RGB", Price: 450000, ImageURL: "https://picsum.photos/200?random=3"},
		{Name: "USB-C Hub", Description: "7-in-1 adapter", Price: 189000, ImageURL: "https://picsum.photos/200?random=4"},
		{Name: "Desk Lamp", Description: "LED adjustable", Price: 159000, ImageURL: "https://picsum.photos/200?random=5"},
	}
	for i := range products {
		db.Create(&products[i])
	}
	log.Println("Dummy products seeded")
}

func listProducts(c *gin.Context) {
	var products []Product
	if err := db.Find(&products).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, products)
}

func getProduct(c *gin.Context) {
	var p Product
	if err := db.First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}
	c.JSON(http.StatusOK, p)
}

// createCheckout — Hosted Checkout (Payment Link v2). Redirect user ke checkout.xendit.co.
func createCheckout(c *gin.Context) {
	var req struct {
		ReferenceID string  `json:"reference_id" binding:"required"`
		Amount      float64 `json:"amount" binding:"required"`
		Description string  `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Description == "" {
		req.Description = "Pembayaran"
	}
	base := baseURL(c)
	payload := map[string]interface{}{
		"external_id":           req.ReferenceID,
		"amount":                 req.Amount,
		"description":            req.Description,
		"currency":               "IDR",
		"invoice_duration":       86400,
		"success_redirect_url":   base + "/payment/" + req.ReferenceID + "?status=success",
		"failure_redirect_url":   base + "/payment/" + req.ReferenceID + "?status=failure",
	}
	jsonData, _ := json.Marshal(payload)
	httpReq, err := http.NewRequest("POST", xenditBaseURL+"/v2/invoices", bytes.NewBuffer(jsonData))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	secretKey := os.Getenv("XENDIT_SECRET_KEY")
	if secretKey == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "XENDIT_SECRET_KEY not set"})
		return
	}
	httpReq.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(secretKey+":")))
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var result map[string]interface{}
	_ = json.Unmarshal(body, &result)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		c.JSON(resp.StatusCode, result)
		return
	}
	invoiceID, _ := result["id"].(string)
	invoiceURL, _ := result["invoice_url"].(string)
	status, _ := result["status"].(string)
	payment := Payment{
		ReferenceID:      req.ReferenceID,
		PaymentRequestID: invoiceID,
		ChannelCode:      "HOSTED",
		Type:              "PAY",
		Country:           "ID",
		Currency:          "IDR",
		Amount:            req.Amount,
		RequestAmount:     req.Amount,
		Status:            status,
		Description:       req.Description,
		CheckoutURL:       invoiceURL,
	}
	if err := db.Create(&payment).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal simpan payment: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"reference_id": req.ReferenceID,
		"checkout_url": invoiceURL,
		"status":       status,
	})
}

// checkStatus — cek status invoice (Payment Link v2), update DB, return status.
func checkStatus(c *gin.Context) {
	refID := c.Param("reference_id")
	var payment Payment
	if err := db.Where("reference_id = ?", refID).First(&payment).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if payment.PaymentRequestID == "" {
		c.JSON(http.StatusOK, gin.H{"reference_id": payment.ReferenceID, "status": payment.Status})
		return
	}
	// Hosted (invoice) vs Payment Request v3
	if payment.ChannelCode == "HOSTED" {
		httpReq, _ := http.NewRequest("GET", xenditBaseURL+"/v2/invoices/"+payment.PaymentRequestID, nil)
		secretKey := os.Getenv("XENDIT_SECRET_KEY")
		if secretKey == "" {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "XENDIT_SECRET_KEY not set"})
			return
		}
		httpReq.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(secretKey+":")))
		resp, err := http.DefaultClient.Do(httpReq)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		var res map[string]interface{}
		_ = json.Unmarshal(b, &res)
		if resp.StatusCode != http.StatusOK {
			c.JSON(resp.StatusCode, res)
			return
		}
		newStatus, _ := res["status"].(string)
		db.Model(&payment).Update("status", newStatus)
		c.JSON(http.StatusOK, gin.H{"reference_id": payment.ReferenceID, "status": newStatus, "amount": payment.Amount, "currency": payment.Currency, "checkout_url": payment.CheckoutURL})
		return
	}
	// Payment Request v3
	checkPaymentStatus(c)
}

func createPayment(c *gin.Context) {
	var body struct {
		ReferenceID       string                 `json:"reference_id" binding:"required"`
		Type              string                 `json:"type" binding:"required"`       // PAY, PAY_AND_SAVE, REUSABLE_PAYMENT_CODE
		ChannelCode       string                 `json:"channel_code" binding:"required"`
		Country           string                 `json:"country" binding:"required"`
		Currency          string                 `json:"currency" binding:"required"`
		RequestAmount     float64                `json:"request_amount" binding:"required"`
		CaptureMethod     string                 `json:"capture_method"`
		Description       string                 `json:"description"`
		Metadata          map[string]interface{} `json:"metadata"`
		PaymentTokenID    string                 `json:"payment_token_id"`
		ChannelProperties map[string]interface{} `json:"channel_properties"`
		Customer          map[string]interface{} `json:"customer"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.CaptureMethod == "" {
		body.CaptureMethod = "AUTOMATIC"
	}

	req := XenditPaymentRequest{
		ReferenceID:       body.ReferenceID,
		Type:              body.Type,
		Country:           body.Country,
		Currency:          body.Currency,
		RequestAmount:     body.RequestAmount,
		CaptureMethod:     body.CaptureMethod,
		ChannelCode:       body.ChannelCode,
		ChannelProperties: body.ChannelProperties,
		Description:       body.Description,
		Metadata:          body.Metadata,
		PaymentTokenID:    body.PaymentTokenID,
		Customer:          body.Customer,
	}
	if body.ChannelProperties == nil {
		req.ChannelProperties = map[string]interface{}{}
	}
	// Default URLs for redirect channels
	if _, ok := req.ChannelProperties["success_return_url"]; !ok && needsReturnURL(body.ChannelCode) {
		req.ChannelProperties["success_return_url"] = baseURL(c) + "/payment/" + body.ReferenceID + "?status=success"
		req.ChannelProperties["failure_return_url"] = baseURL(c) + "/payment/" + body.ReferenceID + "?status=failure"
	}

	reqBody, _ := json.Marshal(req)
	httpReq, err := http.NewRequest("POST", xenditBaseURL+"/v3/payment_requests", bytes.NewReader(reqBody))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	secretKey := os.Getenv("XENDIT_SECRET_KEY")
	if secretKey == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "XENDIT_SECRET_KEY not set"})
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(secretKey+":")))
	httpReq.Header.Set("api-version", xenditAPIVersion)
	if forUserID := os.Getenv("XENDIT_FOR_USER_ID"); forUserID != "" {
		httpReq.Header.Set("for-user-id", forUserID)
	}

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	var result map[string]interface{}
	_ = json.Unmarshal(respBody, &result)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		c.JSON(resp.StatusCode, result)
		return
	}

	paymentRequestID, _ := result["payment_request_id"].(string)
	status, _ := result["status"].(string)
	checkoutURL := extractCheckoutURL(result["actions"])

	country := body.Country
	if country == "" {
		country = "ID"
	}
	pay := Payment{
		ReferenceID:      body.ReferenceID,
		PaymentRequestID: paymentRequestID,
		ChannelCode:      body.ChannelCode,
		Type:             body.Type,
		Country:          country,
		Currency:         body.Currency,
		Amount:           body.RequestAmount,
		RequestAmount:    body.RequestAmount,
		Status:           status,
		Description:      body.Description,
		CheckoutURL:      checkoutURL,
	}
	db.Create(&pay)

	c.JSON(http.StatusOK, gin.H{
		"reference_id":  body.ReferenceID,
		"checkout_url":  checkoutURL,
		"status":        status,
		"payment_request_id": paymentRequestID,
	})
}

func extractCheckoutURL(actions interface{}) string {
	arr, ok := actions.([]interface{})
	if !ok || len(arr) == 0 {
		return ""
	}
	for _, a := range arr {
		m, ok := a.(map[string]interface{})
		if !ok {
			continue
		}
		if v, _ := m["value"].(string); v != "" && (m["type"] == "REDIRECT_CUSTOMER" || m["descriptor"] == "WEB_URL") {
			return v
		}
		if v, _ := m["url"].(string); v != "" {
			return v
		}
	}
	return ""
}

func needsReturnURL(channel string) bool {
	switch channel {
	case "CARDS", "SHOPEEPAY", "BPI_DIRECT_DEBIT", "TOUCHNGO", "GRABPAY", "GCASH", "PAYMAYA", "DANA", "OVO", "LINKAJA":
		return true
	}
	return false
}

func baseURL(c *gin.Context) string {
	if u := os.Getenv("BASE_URL"); u != "" {
		return strings.TrimSuffix(u, "/")
	}
	scheme := "http"
	if c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	host := c.GetHeader("X-Forwarded-Host")
	if host == "" {
		host = c.Request.Host
	}
	return fmt.Sprintf("%s://%s", scheme, host)
}

func getPaymentStatus(c *gin.Context) {
	refID := c.Param("reference_id")
	var pay Payment
	if err := db.Where("reference_id = ?", refID).First(&pay).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "payment not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"reference_id": pay.ReferenceID,
		"status":       pay.Status,
		"amount":       pay.Amount,
		"currency":    pay.Currency,
		"channel_code": pay.ChannelCode,
		"checkout_url": pay.CheckoutURL,
		"created_at":   pay.CreatedAt,
	})
}

// checkPaymentStatus memanggil Xendit GET payment request, update status di DB, return status terbaru
func checkPaymentStatus(c *gin.Context) {
	refID := c.Param("reference_id")
	var pay Payment
	if err := db.Where("reference_id = ?", refID).First(&pay).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "payment not found"})
		return
	}
	if pay.PaymentRequestID == "" {
		c.JSON(http.StatusOK, gin.H{"reference_id": pay.ReferenceID, "status": pay.Status})
		return
	}

	req, err := http.NewRequest("GET", xenditBaseURL+"/v3/payment_requests/"+pay.PaymentRequestID, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	secretKey := os.Getenv("XENDIT_SECRET_KEY")
	if secretKey == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "XENDIT_SECRET_KEY not set"})
		return
	}
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(secretKey+":")))
	req.Header.Set("api-version", xenditAPIVersion)
	if forUserID := os.Getenv("XENDIT_FOR_USER_ID"); forUserID != "" {
		req.Header.Set("for-user-id", forUserID)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "invalid response from Xendit"})
		return
	}
	if resp.StatusCode != http.StatusOK {
		c.JSON(resp.StatusCode, result)
		return
	}

	newStatus, _ := result["status"].(string)
	db.Model(&pay).Update("status", newStatus)

	c.JSON(http.StatusOK, gin.H{
		"reference_id": pay.ReferenceID,
		"status":       newStatus,
		"amount":       pay.Amount,
		"currency":    pay.Currency,
		"checkout_url": pay.CheckoutURL,
	})
}

func listPayments(c *gin.Context) {
	var list []Payment
	db.Order("created_at DESC").Limit(50).Find(&list)
	c.JSON(http.StatusOK, list)
}

// listPaymentMethods: VA, E-Wallet, QRIS, Cards (Indonesia + lainnya)
func listPaymentMethods(c *gin.Context) {
	methods := []gin.H{
		{ "type": "PAY", "channel_code": "CARDS", "label": "Credit/Debit Card", "country": "ID", "currency": "IDR", "needs_card": true },
		{ "type": "PAY", "channel_code": "OVO", "label": "OVO", "country": "ID", "currency": "IDR" },
		{ "type": "PAY", "channel_code": "DANA", "label": "DANA", "country": "ID", "currency": "IDR" },
		{ "type": "PAY", "channel_code": "SHOPEEPAY", "label": "ShopeePay", "country": "ID", "currency": "IDR" },
		{ "type": "PAY", "channel_code": "LINKAJA", "label": "LinkAja", "country": "ID", "currency": "IDR" },
		{ "type": "PAY", "channel_code": "QRIS", "label": "QRIS", "country": "ID", "currency": "IDR" },
		{ "type": "PAY", "channel_code": "BCA", "label": "Virtual Account BCA", "country": "ID", "currency": "IDR" },
		{ "type": "PAY", "channel_code": "BNI", "label": "Virtual Account BNI", "country": "ID", "currency": "IDR" },
		{ "type": "PAY", "channel_code": "BRI", "label": "Virtual Account BRI", "country": "ID", "currency": "IDR" },
		{ "type": "PAY", "channel_code": "MANDIRI", "label": "Mandiri VA", "country": "ID", "currency": "IDR" },
		{ "type": "PAY", "channel_code": "SHOPEEPAY", "label": "ShopeePay (PH)", "country": "PH", "currency": "PHP" },
		{ "type": "PAY", "channel_code": "QRPROMPTPAY", "label": "QR PromptPay", "country": "TH", "currency": "THB" },
		{ "type": "PAY", "channel_code": "GRABPAY", "label": "GrabPay", "country": "SG", "currency": "SGD" },
	}
	c.JSON(http.StatusOK, methods)
}

func indexPage(c *gin.Context) {
	var products []Product
	db.Find(&products)
	c.HTML(http.StatusOK, "index.html", gin.H{"Products": products})
}

func checkoutPage(c *gin.Context) {
	c.HTML(http.StatusOK, "checkout.html", nil)
}

func historyPage(c *gin.Context) {
	var list []Payment
	db.Order("created_at DESC").Limit(100).Find(&list)
	c.HTML(http.StatusOK, "history.html", gin.H{"Payments": list})
}

func paymentStatusPage(c *gin.Context) {
	c.HTML(http.StatusOK, "payment.html", gin.H{"ReferenceID": c.Param("reference_id")})
}
