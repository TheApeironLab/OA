import ConfigTab from './ConfigTab'

/**
 * 文件存储管理页(系统管理 → 系统配置 → 文件存储,菜单 path /system/storage)。
 *
 * 存储配置:多套存储配置(local / 阿里云 OSS / S3 兼容)统一管理,
 * 同一时刻仅一条配置生效,切换仅影响新上传,存量文件地址不受影响、无需重启。
 * 页内含「Bucket 概览」卡(对象数/存储用量/地域,实时查询)。
 * 原「文件列表」Tab 已移除:直传 OSS 的文件不落附件登记表(cloud_file),
 * 列表语义易误导;文件管理入口为「网盘 → 文件管理」(上传即登记)。
 */
export default function StoragePage() {
  return <ConfigTab />
}
