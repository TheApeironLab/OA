package oa

import (
	"time"

	"qzt-go-server/internal/model/base"
)

// PaymentTerms are the beneficiary and commercial terms sent for approval.
type PaymentTerms struct {
	CategoryLabel      string `json:"category_label,omitempty" gorm:"-"`
	Category           string `json:"category"`
	OrdinaryNonRelated bool   `json:"ordinary_non_related"`
	Beneficiary        string `json:"beneficiary"`
	Bank               string `json:"bank"`
	AccountNo          string `json:"account_no"`
	Amount             string `json:"amount" gorm:"type:decimal(14,2)"`
	Purpose            string `json:"purpose"`
	Basis              string `json:"basis"`
}

type PaymentRequest struct {
	ID          uint   `json:"id" gorm:"primaryKey"`
	RequestNo   string `json:"request_no"`
	ApplicantID uint   `json:"applicant_id"`
	// OwnerID is the original business applicant, including on cashier-originated retries.
	OwnerID  uint   `json:"owner_id"`
	ParentID *uint  `json:"parent_id" gorm:"uniqueIndex"`
	Kind     string `json:"kind"`
	PaymentTerms
	ApprovalStatus   string `json:"approval_status"`
	SettlementStatus string `json:"settlement_status"`
	PaidBy           uint   `json:"paid_by"`
	PaidDate         string `json:"paid_date"`
	ReceiptNo        string `json:"receipt_no"`
	ReturnBy         uint   `json:"return_by"`
	ReturnDate       string `json:"return_date"`
	ReturnReason     string `json:"return_reason"`
	base.BaseModel
}

func (PaymentRequest) TableName() string { return "oa_payment_request" }

type PaymentEvidence struct {
	ID        uint   `json:"id"`
	FileName  string `json:"file_name"`
	ObjectKey string `json:"object_key"`
}

type PaymentExceptionData struct {
	Kind          string       `json:"kind"`
	SourceNo      string       `json:"source_no"`
	PreviousTerms PaymentTerms `json:"previous_terms"`
	Date          string       `json:"date"`
	Reason        string       `json:"reason"`
}

type PaymentSubmission struct {
	ExceptionData *PaymentExceptionData `json:"exception,omitempty" gorm:"serializer:json;type:json"`
	InstanceID    *uint                 `json:"instance_id" gorm:"uniqueIndex"`
	ID            uint                  `json:"id"`
	RequestID     uint                  `json:"request_id"`
	SubmittedBy   uint                  `json:"submitted_by"`
	Terms         PaymentTerms          `json:"terms" gorm:"serializer:json;type:json"`
	Evidence      []PaymentEvidence     `json:"evidence" gorm:"serializer:json;type:json"`
	CreatedAt     time.Time             `json:"created_at"`
}

func (PaymentSubmission) TableName() string { return "oa_payment_submission" }
