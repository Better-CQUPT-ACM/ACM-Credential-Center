package model

import (
	"errors"
)

type Invalid string

func (e Invalid) Error() string { return string(e) }

var (
	Unauthorized = errors.New("认证无效或已过期，请重新验证")
	FailedLogin  = errors.New("验证失败，请重新输入账号和密码")
	Forbidden    = errors.New("拒绝访问")
	Limited      = errors.New("操作过于频繁，请稍后再试")
	LoginLocked  = errors.New("管理员登录已锁定，请稍后再试")
)

const InvalidClaim = Invalid("无法领取，请检查学号和兑换码或联系组委会")
