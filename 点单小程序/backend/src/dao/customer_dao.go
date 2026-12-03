package dao

import (
	"Boutique/src/api"
	m "Boutique/src/model/http_model"
	"Boutique/src/utils"
	"context"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CustomerDao struct{ Orm *gorm.DB }

func (d *CustomerDao) Register(ctx context.Context, account m.CustomerAccount, session m.CustomerSession) error {
	return d.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&account).Error; err != nil {
			var duplicate *mysql.MySQLError
			if errors.As(err, &duplicate) && duplicate.Number == 1062 {
				return api.Problem(409, "账号已存在，请直接登录")
			}
			return err
		}
		return tx.Create(&session).Error
	})
}

func (d *CustomerDao) Authenticate(ctx context.Context, contact, password, ip string) (m.CustomerAccount, error) {
	var account m.CustomerAccount
	var denied, blocked bool
	err := d.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		key := utils.Fingerprint("cust-login:" + ip + ":" + contact)
		if e := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&m.LoginAttempt{ID: key}).Error; e != nil {
			return e
		}
		var a m.LoginAttempt
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&a, "id = ?", key).Error; e != nil {
			return e
		}
		if a.BlockedUntil != nil && a.BlockedUntil.After(time.Now()) {
			blocked = true
			return nil
		}
		if a.BlockedUntil != nil {
			a.Count = 0
			a.BlockedUntil = nil
		}
		e := tx.Where("identifier = ?", contact).First(&account).Error
		if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		hash := account.PasswordHash
		if hash == "" {
			hash = "$2a$10$7EqJtq98hPqEX7fNZaFWoO5WxhUqjKQ1mJ0Y1aGfFFh14Hk6Cvhva"
		}
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || account.ID == "" {
			denied = true
			a.Count++
			if a.Count >= 5 {
				until := time.Now().Add(time.Minute)
				a.BlockedUntil = &until
			}
			return tx.Save(&a).Error
		}
		a.Count = 0
		a.BlockedUntil = nil
		return tx.Save(&a).Error
	})
	if err != nil {
		return m.CustomerAccount{}, err
	}
	if blocked {
		return m.CustomerAccount{}, api.Problem(429, "登录尝试过多，请一分钟后重试")
	}
	if denied {
		return m.CustomerAccount{}, api.Problem(401, "账号或密码不正确")
	}
	return account, nil
}

func (d *CustomerDao) ByContact(ctx context.Context, contact string) (m.CustomerAccount, error) {
	var account m.CustomerAccount
	err := d.Orm.WithContext(ctx).Where("identifier = ?", contact).First(&account).Error
	return account, err
}

func (d *CustomerDao) CreateSession(ctx context.Context, session m.CustomerSession) error {
	return d.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("customer_id = ? AND expires_at <= ?", session.CustomerID, time.Now()).Delete(&m.CustomerSession{}).Error; err != nil {
			return err
		}
		return tx.Create(&session).Error
	})
}

func (d *CustomerDao) SessionAccount(ctx context.Context, hash string) (m.CustomerAccount, error) {
	var account m.CustomerAccount
	err := d.Orm.WithContext(ctx).Where("id = (?)", d.Orm.Model(&m.CustomerSession{}).
		Select("customer_id").Where("token_hash = ? AND expires_at > ?", hash, time.Now())).First(&account).Error
	return account, err
}

func (d *CustomerDao) DeleteSession(ctx context.Context, hash string) error {
	return d.Orm.WithContext(ctx).Delete(&m.CustomerSession{}, "token_hash = ?", hash).Error
}

func (d *CustomerDao) UpdateProfile(ctx context.Context, account m.CustomerAccount, input m.CustomerProfileInput) (m.CustomerAccount, error) {
	account.Name, account.Dorm = input.Name, input.Dorm
	err := d.Orm.WithContext(ctx).Model(&account).Select("name", "dorm").Updates(account).Error
	return account, err
}
