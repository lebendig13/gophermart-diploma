package model

type UserIn struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

type User struct {
	UserID       int64
	Login        string
	PasswordHash string
}
