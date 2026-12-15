package api

// TutorialResponse is one published, watchable video and how far the caller got in it.
type TutorialResponse struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Duration    int    `json:"duration"`
	PlaybackID  string `json:"playback_id"`
	Position    int    `json:"position"`
	Percent     int    `json:"percent"`
	Completed   bool   `json:"completed"`
}

// ListTutorialsResponse is GET /tutorials. Welcome is the video to open on the account's first visit, else null.
type ListTutorialsResponse struct {
	Items   []TutorialResponse `json:"items"`
	Welcome *string            `json:"welcome"`
}

// TutorialProgressRequest is what the player reports.
type TutorialProgressRequest struct {
	Event       string  `json:"event"`
	CurrentTime float64 `json:"current_time"`
	Duration    float64 `json:"duration"`
}

// TutorialRequest creates a tutorial or changes its words and state.
type TutorialRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Welcome     bool   `json:"welcome"`
}

// CreateTutorialResponse carries the Mux address the admin's browser sends the file to.
type CreateTutorialResponse struct {
	ID        string `json:"id"`
	UploadURL string `json:"upload_url"`
}

// AdminTutorialResponse is one tutorial as the team sees it.
type AdminTutorialResponse struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Duration    int    `json:"duration"`
	Status      string `json:"status"`
	Welcome     bool   `json:"welcome"`
	Plays       int    `json:"plays"`
	Completions int    `json:"completions"`
	Processing  bool   `json:"processing"`
	Failed      bool   `json:"failed"`
}

// ListAdminTutorialsResponse is GET /admin/tutorials.
type ListAdminTutorialsResponse struct {
	Items []AdminTutorialResponse `json:"items"`
}
