package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"crypto/rand"
	"math/big"
	"strings"
)

type GenerateRequest struct {
	Versions map[int64]int `json:"versions"`
	IDs      []int64       `json:"ids"`
	Account  *AccountRule  `json:"account"`
	Password *PasswordRule `json:"password"`
}

type AccountRule struct {
	Mode      string `json:"mode"`
	Length    *int   `json:"length"`
	Suffix    string `json:"suffix"`
	Overwrite bool   `json:"overwrite"`
}

type PasswordRule struct {
	Mode      string   `json:"mode"`
	Length    *int     `json:"length"`
	Blocks    []string `json:"blocks"`
	Separator string   `json:"separator"`
	Overwrite bool     `json:"overwrite"`
}

const (
	lower      = "abcdefghijklmnopqrstuvwxyz"
	upper      = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digits     = "0123456789"
	symbols    = "!@#$%&*?_"
	separators = "-_#@"
)

// Each position has its own alphabet, including each gap between blocks.
var passwordBlocks = map[string][]string{
	"word":   {"BCDFGHJKLMNPQRSTVWXYZ", "aeiou", "bcdfghjklmnpqrstvwxyz", "aeiou"},
	"digits": {digits, digits, digits, digits},
	"two":    {digits, digits},
	"upper":  {upper, upper, upper, upper},
	"lower":  {lower, lower, lower, lower},
	"cap":    {upper},
	"symbol": {symbols},
}

func randomPositions(length *int, alphabet string) ([]string, error) {
	n := 10
	if length != nil {
		n = *length
	}
	if n < 8 || n > 20 {
		return nil, model.Invalid("随机生成长度须为 8 至 20 位")
	}
	positions := make([]string, n)
	for i := range positions {
		positions[i] = alphabet
	}
	return positions, nil
}

func (r *AccountRule) positions() ([]string, error) {
	if r == nil {
		return nil, nil
	}
	switch r.Mode {
	case "random":
		if r.Suffix != "" {
			return nil, model.Invalid("全随机账号不能设置后缀")
		}
		return randomPositions(r.Length, lower+digits)
	case "student":
		r.Suffix = strings.TrimSpace(r.Suffix)
		if r.Length != nil {
			return nil, model.Invalid("按学号生成不能指定长度")
		}
		if r.Suffix != "" && !ValidStudentID(r.Suffix) {
			return nil, model.Invalid("账号后缀最多 64 个字符，不能包含空白、控制或隐藏格式字符")
		}
		return nil, nil
	default:
		return nil, model.Invalid("账号生成模式无效")
	}
}

func (r *PasswordRule) positions() ([]string, error) {
	if r == nil {
		return nil, nil
	}
	switch r.Mode {
	case "random":
		if r.Blocks != nil || r.Separator != "" {
			return nil, model.Invalid("随机密码不能设置方块或分隔符")
		}
		return randomPositions(r.Length, lower+upper+digits+symbols)
	case "pattern":
		if r.Length != nil {
			return nil, model.Invalid("易记密码长度由方块和分隔符决定")
		}
	default:
		return nil, model.Invalid("密码生成模式无效")
	}
	separator := r.Separator
	if separator == "random" {
		separator = separators
	} else if separator != "" && (len(separator) != 1 || !strings.Contains(separators, separator)) {
		return nil, model.Invalid("密码分隔符无效")
	}
	var positions []string
	for i, name := range r.Blocks {
		block, ok := passwordBlocks[name]
		if !ok {
			return nil, model.Invalid("密码方块类型无效")
		}
		if i > 0 && separator != "" {
			positions = append(positions, separator)
		}
		positions = append(positions, block...)
		if len(positions) > 20 {
			return nil, model.Invalid("易记密码含分隔符最多 20 位")
		}
	}
	if len(positions) < 8 {
		return nil, model.Invalid("易记密码含分隔符至少 8 位")
	}
	return positions, nil
}

func randomText(positions []string, strong bool) (string, error) {
	buf := make([]byte, len(positions))
	for {
		for i, alphabet := range positions {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
			if err != nil {
				return "", err
			}
			buf[i] = alphabet[n.Int64()]
		}
		// Reject the whole candidate to keep every valid strong password equally likely.
		text := string(buf)
		if !strong || strings.ContainsAny(text, lower) && strings.ContainsAny(text, upper) &&
			strings.ContainsAny(text, digits) && strings.ContainsAny(text, symbols) {
			return text, nil
		}
	}
}

func randomAccount(tx *repository.Tx, eid int64, positions []string) (string, error) {
	for {
		username, err := randomText(positions, false)
		if err != nil {
			return "", err
		}
		taken, err := tx.AccountTaken(eid, username)
		if err != nil {
			return "", err
		}
		if !taken {
			return username, nil
		}
	}
}

func (s *Service) Generate(session model.Session, eid int64, req GenerateRequest) (int, error) {
	if len(req.IDs) == 0 || len(req.IDs) > maxRows {
		return 0, model.Invalid("每次请选择 1 至 5000 位选手")
	}
	if req.Account == nil && req.Password == nil {
		return 0, model.Invalid("请选择生成账号或密码")
	}
	accounts, err := req.Account.positions()
	if err != nil {
		return 0, err
	}
	passwords, err := req.Password.positions()
	if err != nil {
		return 0, err
	}
	count := 0
	err = s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if err := tx.OpenEvent(eid); err != nil {
			return err
		}
		rows, err := tx.Credentials(eid, req.IDs)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.Locked {
				return model.Invalid("不能为已签发或已领取的选手生成账号密码")
			}
			account := req.Account != nil && (req.Account.Overwrite || row.Username == "")
			password := req.Password != nil && (req.Password.Overwrite || row.Password == "")
			if !account && !password {
				continue
			}
			if (account && row.Username != "" || password && row.Password != "") && req.Versions[row.ID] != row.Revision {
				return model.Invalid("账号或密码已变更，请刷新名单后重新确认")
			}
			if account {
				if req.Account.Mode == "student" {
					if row.StudentID == "" {
						return model.Invalid("按学号生成账号前请先补录学号")
					}
					row.Username = row.StudentID + req.Account.Suffix
				} else {
					row.Username, err = randomAccount(tx, eid, accounts)
					if err != nil {
						return err
					}
				}
			}
			if password {
				row.Password, err = randomText(passwords, req.Password.Mode == "random")
				if err != nil {
					return err
				}
			}
			if err := tx.SaveCredentials(eid, row); err != nil {
				return err
			}
			count++
		}
		if count == 0 {
			return model.Invalid("所选字段均已填写，无需生成")
		}
		return tx.Audit("生成账号密码", target(eid, count))
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}
