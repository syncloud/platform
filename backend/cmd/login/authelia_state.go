package main

type AutheliaState struct {
	Status string            `json:"status"`
	Data   AutheliaStateData `json:"data"`
}
