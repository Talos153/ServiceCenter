package validator

import (
	"errors"
	"regexp"
	"strings"
)

var phoneRe = regexp.MustCompile(`^\+7 \(\d{3}\) \d{3}-\d{2}-\d{2}$`)

type Validator struct{}

func New() *Validator {
	return &Validator{}
}

func (v *Validator) ValidateClient(fullName, phone string) error {
	if strings.TrimSpace(fullName) == "" {
		return errors.New("ФИО обязательно для заполнения")
	}
	if strings.TrimSpace(phone) == "" {
		return errors.New("Телефон обязателен для заполнения")
	}
	if !phoneRe.MatchString(strings.TrimSpace(phone)) {
		return errors.New("Телефон должен быть в формате +7 (999) 123-45-67")
	}
	return nil
}

func (v *Validator) ValidatePart(name, sku string, price float64, quantity int) error {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(sku) == "" {
		return errors.New("Название и артикул обязательны")
	}
	if price <= 0 {
		return errors.New("Цена должна быть больше 0")
	}
	if quantity < 0 {
		return errors.New("Количество не может быть отрицательным")
	}
	return nil
}

func (v *Validator) ValidateService(name string, price float64) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("Название услуги обязательно")
	}
	if price <= 0 {
		return errors.New("Цена должна быть больше 0")
	}
	return nil
}