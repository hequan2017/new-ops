// Package repo container 数据访问层：只做查询与写库；业务规则（接入点校验、TLS 装配、巡检与采集编排、
// compose 命令拼装、应用模板渲染）留在 service。
// 方法首参 db 为当前会话（全局库或事务 tx），由 service 决定传入哪一个；本包禁止 import global。
//
// 按聚合根拆分方法所在文件：Repo 为无状态结构体，方法可分散在同包多个文件
// （每个 service 文件对应一个同名 repo 文件），各文件内以注释分节即可。
package repo

// Repo container 数据访问（无状态，可零值使用）
type Repo struct{}
