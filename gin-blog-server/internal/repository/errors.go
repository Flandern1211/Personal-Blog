package repository

import "errors"

// ErrRecordNotFound 仓储层统一的数据不存在错误。
// 各仓储方法在内部捕获 GORM 的 ErrRecordNotFound 并转换为本错误，
// 使 service 层无需感知底层 ORM。
var ErrRecordNotFound = errors.New("record not found")
