package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Patient struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

type QueueTicket struct {
	ID         string     `json:"id"`
	Clinic     string     `json:"clinic"`
	TicketDate time.Time  `json:"ticket_date"`
	Number     int        `json:"number"`
	Status     string     `json:"status"`
	PatientID  string     `json:"patient_id"`
	CreatedAt  time.Time  `json:"created_at"`
	CalledAt   *time.Time `json:"called_at,omitempty"`
}

type QueueRepository struct {
	db *pgxpool.Pool
}

func NewQueueRepository(db *pgxpool.Pool) *QueueRepository {
	return &QueueRepository{db: db}
}

// CreatePatient membuat pasien baru dan mengembalikan ID-nya.
func (r *QueueRepository) CreatePatient(ctx context.Context, name, phone string) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `
        INSERT INTO patients (name, phone)
        VALUES ($1, $2)
        RETURNING id
    `, name, phone).Scan(&id)
	return id, err
}

// TakeQueue mengambil nomor antrian berikutnya per clinic per hari.
func (r *QueueRepository) TakeQueue(ctx context.Context, clinic string, patientID string) (*QueueTicket, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Format date sebagai string YYYY-MM-DD agar aman ke kolom DATE
	todayStr := time.Now().Format("2006-01-02")

	// Ambil nomor terakhir hari ini untuk klinik tsb
	var lastNumber int
	err = tx.QueryRow(ctx, `
        SELECT COALESCE(MAX(number), 0)
        FROM queue_tickets
        WHERE clinic = $1 AND ticket_date = $2
    `, clinic, todayStr).Scan(&lastNumber)
	if err != nil {
		return nil, err
	}

	nextNumber := lastNumber + 1

	var ticket QueueTicket
	err = tx.QueryRow(ctx, `
        INSERT INTO queue_tickets (clinic, ticket_date, number, status, patient_id)
        VALUES ($1, $2, $3, 'waiting', $4)
        RETURNING id, clinic, ticket_date, number, status, patient_id, created_at, called_at
    `, clinic, todayStr, nextNumber, patientID).Scan(
		&ticket.ID,
		&ticket.Clinic,
		&ticket.TicketDate,
		&ticket.Number,
		&ticket.Status,
		&ticket.PatientID,
		&ticket.CreatedAt,
		&ticket.CalledAt,
	)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &ticket, nil
}

// CallNext memanggil antrian berikutnya (waiting terkecil) dan set status=called.
func (r *QueueRepository) CallNext(ctx context.Context, clinic string) (*QueueTicket, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	todayStr := time.Now().Format("2006-01-02")

	// Cari nomor waiting terkecil
	var ticket QueueTicket
	err = tx.QueryRow(ctx, `
        SELECT id, clinic, ticket_date, number, status, patient_id, created_at, called_at
        FROM queue_tickets
        WHERE clinic = $1
          AND ticket_date = $2
          AND status = 'waiting'
        ORDER BY number ASC
        LIMIT 1
        FOR UPDATE SKIP LOCKED
    `, clinic, todayStr).Scan(
		&ticket.ID,
		&ticket.Clinic,
		&ticket.TicketDate,
		&ticket.Number,
		&ticket.Status,
		&ticket.PatientID,
		&ticket.CreatedAt,
		&ticket.CalledAt,
	)
	if err != nil {
		return nil, err
	}

	now := time.Now()

	_, err = tx.Exec(ctx, `
        UPDATE queue_tickets
        SET status = 'called',
            called_at = $2
        WHERE id = $1
    `, ticket.ID, now)
	if err != nil {
		return nil, err
	}

	ticket.Status = "called"
	ticket.CalledAt = &now

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &ticket, nil
}

// ListToday menampilkan antrian klinik hari ini, bisa filter status ("" untuk semua).
func (r *QueueRepository) ListToday(ctx context.Context, clinic, status string) ([]QueueTicket, error) {
	todayStr := time.Now().Format("2006-01-02")

	rows, err := r.db.Query(ctx, `
        SELECT id, clinic, ticket_date, number, status, patient_id, created_at, called_at
        FROM queue_tickets
        WHERE clinic = $1
          AND ticket_date = $2
          AND ($3 = '' OR status = $3)
        ORDER BY number ASC
    `, clinic, todayStr, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []QueueTicket
	for rows.Next() {
		var t QueueTicket
		if err := rows.Scan(
			&t.ID,
			&t.Clinic,
			&t.TicketDate,
			&t.Number,
			&t.Status,
			&t.PatientID,
			&t.CreatedAt,
			&t.CalledAt,
		); err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}

// ResetClinicToday menghapus semua antrian hari ini di clinic tertentu (opsional, tidak dipakai handler).
func (r *QueueRepository) ResetClinicToday(ctx context.Context, clinic string) error {
	todayStr := time.Now().Format("2006-01-02")
	_, err := r.db.Exec(ctx, `
        DELETE FROM queue_tickets
        WHERE clinic = $1
          AND ticket_date = $2
    `, clinic, todayStr)
	return err
}
