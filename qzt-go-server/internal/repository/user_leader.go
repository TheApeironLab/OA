package repository

import (
	"context"
	"errors"

	"gorm.io/gorm/clause"
	"qzt-go-server/internal/model"
)

// ValidateUserLeader checks an entire proposed chain under the same row locks
// used by employee binding and system account edits. Zero clears the leader.
func ValidateUserLeader(ctx context.Context, subject, leader uint) error {
	seen := map[uint]bool{subject: true}
	for leader != 0 {
		if seen[leader] {
			return errors.New("直属主管不能指向本人或形成循环")
		}
		seen[leader] = true
		var next model.SysUser
		if err := DBFrom(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&next, leader).Error; err != nil {
			return NotFoundOr(err, "直属主管账号不存在")
		}
		allowed, err := VasiMemberAllowed(ctx, &next)
		if err != nil {
			return err
		}
		if !allowed {
			return errors.New("直属主管已停用或不在有效的成员目录中")
		}
		if next.LeaderID == nil {
			return nil
		}
		leader = *next.LeaderID
	}
	return nil
}
