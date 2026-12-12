// Package repo term 数据访问层：只做查询与写库；业务规则（跳板链校验、SSH/SFTP 会话、命令抽取、
// 流镜像游标翻页口径）留在 service。
// 方法首参 db 为当前会话，由 service 决定传入哪一个（显式注入或底座全局库）；本包禁止 import global。
package repo

// Repo term 数据访问（无状态，可零值使用）
type Repo struct{}
