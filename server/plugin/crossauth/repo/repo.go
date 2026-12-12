// Package repo crossauth 数据访问层：只做查询与写库；业务规则（协议/状态白名单、入参校验、
// 状态机与事务编排、加解密）留在 service。方法首参 db 为当前会话（全局库或事务 tx），
// 由 service 决定传入哪一个；本包禁止 import global。
//
// 按聚合根拆分方法所在文件：Repo 为无状态结构体，方法可分散在同包多个文件
// （federation/trust/role/matrix、sso/mfa/grant/lifecycle、opsticket/drill/auditlog/access/monitor、
// compute/keyrot/classify 等），各文件以注释分节即可。
package repo

// Repo crossauth 数据访问（无状态，可零值使用）
type Repo struct{}
