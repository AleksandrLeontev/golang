-- +goose Up
CREATE TABLE task_pdfs (
    id         BIGSERIAL PRIMARY KEY,
    task_id    BIGINT NOT NULL UNIQUE REFERENCES tasks(id) ON DELETE CASCADE,
    pdf_url    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE task_pdfs;
