package approval

import (
	"context"

	apprmodel "qzt-go-server/internal/model/approval"
)

// AttachLatestIDs 只关联业务列表已经授权返回的单据。不读取审批内容，详情和轨迹仍由审批接口鉴权。
func AttachLatestIDs(ctx context.Context, formType string, targets map[uint]*uint, userID uint) error {
	if len(targets) == 0 {
		return nil
	}
	ids := make([]uint, 0, len(targets))
	for id := range targets {
		ids = append(ids, id)
	}
	db := repoDB(ctx)
	query := db.Model(&apprmodel.ApprovalInstance{}).
		Where("type = ? AND resource_id IN ?", formType, ids)
	// 用印列表还包括保管人待办，审批权限限提交人、审批人和委托人。
	if formType == apprmodel.FormTypeSeal {
		assigned := db.Model(&apprmodel.ApprovalTask{}).Select("instance_id").
			Where("approver_id = ? OR delegator_id = ?", userID, userID)
		query = query.Where("(submitter_id = ? OR id IN (?))", userID, assigned)
	}
	var rows []struct{ ResourceID, ID uint }
	if err := query.Select("resource_id, MAX(id) AS id").Group("resource_id").Scan(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		*targets[row.ResourceID] = row.ID
	}
	return nil
}
