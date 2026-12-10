## Chirpy

A backend implementation in GO.

## Running the server

- Make sure the database is listening in the background: `systemctl start postgresql`
- To run DB migrations: `goose postgres <DB_URL> up `
- `sqlc generate`
- `go run .`

## To Check the tables in the db

- inside `psql <DB_URL>`
- Type `\dt`
