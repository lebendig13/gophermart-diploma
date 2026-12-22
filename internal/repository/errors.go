package repository

import "errors"

// Ошибки хранилища, по которым HTTP-слой выбирает код ответа
var (
	ErrLoginTaken           = errors.New("login already taken")
	ErrNotFound             = errors.New("not found")
	ErrOrderExistsSameUser  = errors.New("order already uploaded by this user")
	ErrOrderExistsOtherUser = errors.New("order already uploaded by another user")
	ErrInsufficientFunds    = errors.New("insufficient funds")
	ErrWithdrawalExists     = errors.New("withdrawal for this order already exists")
)
