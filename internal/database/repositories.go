package database

type Repositories struct {
	Messages *MessageRepository
	Sessions *SessionRepository
}

func InitRepositories(db *DB) *Repositories {
	return &Repositories{
		Messages: &MessageRepository{conn: db.conn},
		Sessions: &SessionRepository{conn: db.conn},
	}
}
