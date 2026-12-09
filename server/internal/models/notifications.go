package models

type ChoreReminders struct {
	Enabled       bool      `json:"enabled"`
	Times         [2]string `json:"times"`
	Timezone      string    `json:"timezone"`
	PushAvailable bool      `json:"pushAvailable"`
}

type BroadcastResult struct {
	Accepted int `json:"accepted"`
	Failed   int `json:"failed"`
}
