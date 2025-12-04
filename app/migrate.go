package main

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RunMigrations menjalankan migrasi schema dasar untuk sistem antrian klinik.
// Bisa dipakai untuk DB lokal maupun DB di Docker, tergantung connection string.
func RunMigrations(ctx context.Context, db *pgxpool.Pool) error {
	log.Println("[migrate] running migrations...")

	// 1. Extension untuk UUID (boleh di-skip kalau tidak perlu)
	_, err := db.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS "uuid-ossp";`)
	if err != nil {
		// Jangan langsung fatal, tapi log supaya tahu kalau nggak bisa bikin extension
		log.Printf("[migrate] warning: failed to create extension uuid-ossp: %v\n", err)
	}

	// 2. Tabel patients
	_, err = db.Exec(ctx, `
        CREATE TABLE IF NOT EXISTS patients (
            id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
            name        VARCHAR(100) NOT NULL,
            phone       VARCHAR(30),
            created_at  TIMESTAMP NOT NULL DEFAULT NOW()
        );
    `)
	if err != nil {
		return err
	}

	// 3. Tabel queue_tickets
	_, err = db.Exec(ctx, `
        CREATE TABLE IF NOT EXISTS queue_tickets (
            id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
            clinic      VARCHAR(50) NOT NULL,
            ticket_date DATE NOT NULL,
            number      INT NOT NULL,
            status      VARCHAR(20) NOT NULL,
            patient_id  UUID REFERENCES patients(id),
            created_at  TIMESTAMP NOT NULL DEFAULT NOW(),
            called_at   TIMESTAMP
        );
    `)
	if err != nil {
		return err
	}

	// 4. Index untuk mempercepat query
	_, err = db.Exec(ctx, `
        CREATE INDEX IF NOT EXISTS idx_queue_clinic_date_status
            ON queue_tickets (clinic, ticket_date, status, number);
    `)
	if err != nil {
		return err
	}

	log.Println("[migrate] migrations completed successfully")
	return nil
}
