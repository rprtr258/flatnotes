package internal

type NoteResponseModel struct {
	Title        string `json:"title"`
	LastModified int64  `json:"lastModified"`
}

type NoteContentResponseModel struct {
	NoteResponseModel
	Content  string `json:"content"`
	Revision string `json:"revision,omitempty"`
}

type NotePatchModel struct {
	NewTitle   *string `json:"newTitle"`
	NewContent *string `json:"newContent"`
}

type TodoItemModel struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type NoteTodosModel struct {
	Title        string          `json:"title"`
	LastModified int64           `json:"lastModified"`
	Todos        []TodoItemModel `json:"todos"`
}
