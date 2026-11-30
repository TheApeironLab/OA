package storage

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
)

// bucket_info.go 桶概览可选能力(管理端「存储配置→Bucket 概览」用)。
// Uploader 主接口不含此能力,调用方用类型断言探测:
//
//	if st, ok := uploader.(storage.BucketStater); ok { st.BucketStat() }
//
// OSS 走 GetBucketInfo + GetBucketStat(官方统计口径,数据为前一日);
// Local 走目录实时统计;S3 驱动暂不实现(断言失败返回不支持提示)。

// BucketStatInfo 桶概览信息。
type BucketStatInfo struct {
	Driver           string `json:"driver"`            // oss / local
	BucketName       string `json:"bucket_name"`       // 公共桶名(local 为存储目录路径)
	Endpoint         string `json:"endpoint"`          // 配置的 endpoint(local 为空)
	ExtranetEndpoint string `json:"extranet_endpoint"` // OSS 桶外网 endpoint(实时查询)
	IntranetEndpoint string `json:"intranet_endpoint"` // OSS 桶内网 endpoint(实时查询)
	Location         string `json:"location"`          // OSS 地域(如 oss-cn-guangzhou)
	CreationDate     string `json:"creation_date"`     // 桶创建时间(RFC3339;local 为空)
	ObjectCount      int64  `json:"object_count"`      // 公共桶对象数
	StorageBytes     int64  `json:"storage_bytes"`     // 公共桶存储字节
	StatDate         string `json:"stat_date"`         // 统计口径日期(空=实时)
	PrivateEnabled   bool   `json:"private_enabled"`   // 私有桶是否启用
	Note             string `json:"note"`              // 附加说明
}

// BucketStater 桶概览可选能力接口。
type BucketStater interface {
	// BucketStat 返回公共桶概览。实现不应因单次统计失败而整体报错,
	// 尽量返回部分信息并在 Note 中说明降级口径。
	BucketStat() (*BucketStatInfo, error)
}

// BucketStat 实现 BucketStater:阿里云 OSS 桶概览。
// GetBucketStat 是官方统计接口(免费、无压力),数据为 T-1 日口径;
// 统计不可用时(新桶/权限受限)退化 ListObjectsV2 实时计数,上限 10 万对象。
// GetBucketInfo/GetBucketStat 为 client 级管理 API,私有桶未配置时同样可查公共桶。
func (s *OSS) BucketStat() (*BucketStatInfo, error) {
	info := &BucketStatInfo{Driver: "oss", BucketName: s.bucketName, Endpoint: s.endpoint}
	if gbi, err := s.client.GetBucketInfo(s.bucketName); err == nil {
		b := gbi.BucketInfo
		info.BucketName = b.Name
		info.Location = b.Location
		info.ExtranetEndpoint = b.ExtranetEndpoint
		info.IntranetEndpoint = b.IntranetEndpoint
		if !b.CreationDate.IsZero() {
			info.CreationDate = b.CreationDate.Format(time.RFC3339)
		}
	} else {
		info.Note = "桶元信息查询失败: " + err.Error() + "; "
	}
	info.PrivateEnabled = s.privateBucket != nil

	// 统计口径:官方 GetBucketStat(T-1)优先,退化实时计数
	yesterday := s.now().AddDate(0, 0, -1).Format("2006-01-02")
	if sbr, err := s.client.GetBucketStat(s.bucketName); err == nil {
		info.ObjectCount = sbr.ObjectCount
		info.StorageBytes = sbr.Storage
		info.StatDate = yesterday
		info.Note += "对象数/用量为 OSS 前一日统计口径。"
		return info, nil
	}

	// 退化:ListObjectsV2 分页实时统计(大桶限 10 万对象,防接口长阻塞)
	var count, total int64
	marker := ""
	for {
		ls, err := s.bucket.ListObjects(oss.Marker(marker), oss.MaxKeys(1000))
		if err != nil {
			info.Note += "对象统计不可用: " + err.Error()
			return info, nil
		}
		for i := range ls.Objects {
			count++
			total += ls.Objects[i].Size
		}
		if !ls.IsTruncated || len(ls.Objects) == 0 {
			break
		}
		marker = ls.NextMarker
		if count >= 100000 {
			info.Note += "对象超过 10 万,统计截断。"
			break
		}
	}
	info.ObjectCount = count
	info.StorageBytes = total
	info.Note += "对象数/用量为实时统计。"
	return info, nil
}

// BucketStat 实现 BucketStater:本地目录实时统计(公共+私有目录合并)。
func (s *Local) BucketStat() (*BucketStatInfo, error) {
	info := &BucketStatInfo{
		Driver:     "local",
		BucketName: s.directory,
		Note:       "本地磁盘实时统计。",
	}
	privateEnabled := s.privateDir != "" && s.privateDir != s.directory
	info.PrivateEnabled = privateEnabled
	dirs := []string{s.directory}
	if privateEnabled {
		dirs = append(dirs, s.privateDir)
	}
	var count, total int64
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // 单点失败不阻断统计
			}
			if d.IsDir() {
				return nil
			}
			fo, err := d.Info()
			if err != nil {
				return nil
			}
			count++
			total += fo.Size()
			return nil
		})
		if err != nil {
			return info, fmt.Errorf("walk storage dir %q: %w", dir, err)
		}
	}
	info.ObjectCount = count
	info.StorageBytes = total
	return info, nil
}
