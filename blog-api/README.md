# Blog API

A small REST API for blog posts written in Go using only the standard library. Posts are stored in memory, so data is lost when the server restarts.

## Run

```sh
go run .                 # listens on :8080
PORT=9000 go run .       # custom port
go test ./...            # run tests
```

## Endpoints

| Method | Path          | Description        | Success |
|--------|---------------|--------------------|---------|
| GET    | `/health`     | Health check       | 200     |
| GET    | `/posts`      | List all posts     | 200     |
| POST   | `/posts`      | Create a post      | 201     |
| GET    | `/posts/{id}` | Get one post       | 200     |
| PUT    | `/posts/{id}` | Replace a post     | 200     |
| DELETE | `/posts/{id}` | Delete a post      | 204     |

Post body (create and update):

```json
{ "title": "Hello", "content": "First post", "author": "Ana" }
```

All three fields are required. Unknown fields are rejected with `400`. Errors are returned as `{"error": "..."}`.

## Example

```sh
curl -X POST localhost:8080/posts -H 'Content-Type: application/json' \
  -d '{"title":"Hello","content":"First post","author":"Ana"}'
curl localhost:8080/posts
```
