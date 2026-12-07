package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type MidtransCardRequest struct {
	OrderID string
	Amount  int64
	TokenID string
	Name    string
	Email   string
	Phone   string
	// Authorize holds the amount on the card (pre-authorization) instead of
	// charging it; SaveToken asks Midtrans for a saved_token_id for later
	// merchant-initiated charges.
	Authorize bool
	SaveToken bool
}

type MidtransCardTransaction struct {
	StatusCode        string `json:"status_code"`
	TransactionID     string `json:"transaction_id"`
	OrderID           string `json:"order_id"`
	GrossAmount       string `json:"gross_amount"`
	Currency          string `json:"currency"`
	PaymentType       string `json:"payment_type"`
	TransactionStatus string `json:"transaction_status"`
	FraudStatus       string `json:"fraud_status"`
	MerchantID        string `json:"merchant_id"`
	RedirectURL       string `json:"redirect_url"`
	// Card charges with save_token_id=true return the saved token. It is a
	// credential for charging the card: never log it.
	SavedTokenID        string `json:"saved_token_id"`
	ChannelResponseCode string `json:"channel_response_code"`
	// StatusMessage explains a rejected request (no card data).
	StatusMessage string `json:"status_message"`
}

// BaseURL must be the Core API origin, not the Snap application origin.
func (p *MidtransProvider) ChargeCard(ctx context.Context, request MidtransCardRequest) (*MidtransCardTransaction, error) {
	if request.TokenID == "" || len(request.TokenID) > 255 || request.Amount < 1 || request.OrderID == "" || len(request.OrderID) > 50 {
		return nil, fmt.Errorf("invalid Midtrans card transaction")
	}
	body := map[string]any{
		"payment_type":        "credit_card",
		"transaction_details": map[string]any{"order_id": request.OrderID, "gross_amount": request.Amount},
		"customer_details":    map[string]string{"first_name": request.Name, "email": request.Email, "phone": request.Phone},
	}
	card := map[string]any{"token_id": request.TokenID, "authentication": true}
	if request.Authorize {
		card["type"] = "authorize"
	}
	if request.SaveToken {
		card["save_token_id"] = true
	}
	body["credit_card"] = card
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return p.cardRequest(ctx, http.MethodPost, "/v2/charge", raw)
}

func (p *MidtransProvider) GetCardTransaction(ctx context.Context, orderID string) (*MidtransCardTransaction, error) {
	return p.cardRequest(ctx, http.MethodGet, "/v2/"+url.PathEscape(orderID)+"/status", nil)
}

// CancelTransaction voids a card transaction that is not settled, such as a
// pre-authorization. Midtrans answers 412 when the acquiring bank does not
// allow it yet (BNI and Mandiri only after capture).
func (p *MidtransProvider) CancelTransaction(ctx context.Context, orderID string) (*MidtransCardTransaction, error) {
	if orderID == "" || len(orderID) > 50 || strings.ContainsAny(orderID, "/?#") {
		return nil, fmt.Errorf("invalid Midtrans order ID")
	}
	return p.cardRequest(ctx, http.MethodPost, "/v2/"+url.PathEscape(orderID)+"/cancel", nil)
}

func (p *MidtransProvider) cardRequest(ctx context.Context, method, path string, body []byte) (*MidtransCardTransaction, error) {
	request, err := http.NewRequestWithContext(ctx, method, p.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.SetBasicAuth(p.ServerKey, "")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := p.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("Midtrans card request: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxMidtransResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxMidtransResponseBytes {
		return nil, fmt.Errorf("Midtrans response exceeds size limit")
	}
	var result MidtransCardTransaction
	if err = json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("invalid Midtrans card response")
	}
	code, _ := strconv.Atoi(result.StatusCode)
	if code == 0 {
		code = response.StatusCode
	}
	// An expired transaction is reported with status_code 407 in a successful
	// HTTP response. It is a transaction status, not a rejected request.
	expiredTransaction := code == 407 && result.TransactionStatus == "expire" && result.TransactionID != ""
	if response.StatusCode < 200 || response.StatusCode >= 300 || ((code < 200 || code >= 300) && !expiredTransaction) {
		message := "card transaction request rejected"
		if text := strings.TrimSpace(result.StatusMessage); text != "" {
			if len(text) > 200 {
				text = text[:200]
			}
			message += ": " + text
		}
		return nil, &MidtransAPIError{StatusCode: code, Message: message}
	}
	if result.RedirectURL != "" && !ValidMidtransAuthenticationURL(result.RedirectURL) {
		return nil, fmt.Errorf("invalid Midtrans authentication URL")
	}
	return &result, nil
}

func ValidMidtransAuthenticationURL(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "card.midtrans.com" || host == "api.midtrans.com" || host == "api.sandbox.midtrans.com" || host == "api.veritrans.co.id" || host == "api.sandbox.veritrans.co.id"
}
