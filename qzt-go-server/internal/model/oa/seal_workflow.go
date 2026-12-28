package oa

import "time"

const (
	GeneralSealScope  = "GENERAL_NON_CONTRACT"
	ContractSealScope = "CONTRACT"
)

type SealWorkflow struct {
	ApplicationID uint       `json:"application_id" gorm:"primaryKey;autoIncrement:false"`
	Scope         string     `json:"scope"`
	Version       uint       `json:"version"`
	FileName      string     `json:"file_name"`
	SHA256        string     `json:"sha256" gorm:"column:sha256"`
	CompletedAt   *time.Time `json:"completed_at"`
	CompletedBy   uint       `json:"completed_by"`
	ActualCopies  int        `json:"actual_copies"`
}

func (SealWorkflow) TableName() string { return "oa_seal_workflow" }

type SealDocument struct {
	ApplicationID uint      `json:"application_id" gorm:"primaryKey;autoIncrement:false"`
	Version       uint      `json:"version" gorm:"primaryKey;autoIncrement:false"`
	FileName      string    `json:"file_name"`
	SHA256        string    `json:"sha256" gorm:"column:sha256"`
	Content       []byte    `json:"-"`
	UploadedBy    uint      `json:"uploaded_by"`
	CreatedAt     time.Time `json:"created_at"`
}

func (SealDocument) TableName() string { return "oa_seal_document" }

type SealSubmission struct {
	InstanceID    uint   `json:"instance_id" gorm:"primaryKey;autoIncrement:false"`
	ApplicationID uint   `json:"application_id"`
	Version       uint   `json:"version"`
	Copies        int    `json:"copies"`
	SealID        uint   `json:"seal_id"`
	SealName      string `json:"seal_name"`
	Title         string `json:"title"`
	Reason        string `json:"reason"`
	DocumentName  string `json:"document_name"`
}

func (SealSubmission) TableName() string { return "oa_seal_submission" }
