# Blog API

A JSON API for creating, reading, updating, and deleting blog posts. It uses the Go standard library. Run it with Go 1.24 or later.

```sh
cd blog-api
go run .
```

The server listens on `127.0.0.1:8080` by default. Posts persist in `posts.json` in the working directory. Use `-addr` to set the listen address and `-data` to set the data file path. The data file's parent directory must exist. Run one server per data file. The API has no authentication and is intended for local use by default.

| Method | Path | Result |
| --- | --- | --- |
| GET | `/health` | Service status |
| GET | `/posts` | All posts, newest first |
| POST | `/posts` | Create a post and return it with `201 Created` and a `Location` header |
| GET | `/posts/{id}` | Fetch a post |
| PUT | `/posts/{id}` | Replace a post's title and content |
| DELETE | `/posts/{id}` | Delete a post and return `204 No Content` |

Create and update requests require an `application/json` body of at most 1 MiB with nonblank `title` and `content` strings. Posts include an opaque `id` and UTC `created_at` and `updated_at` timestamps. A missing post returns `404 Not Found`.

```sh
curl -i http://127.0.0.1:8080/posts \
  -H 'Content-Type: application/json' \
  -d '{"title":"Hello, world","content":"My first blog post."}'
curl http://127.0.0.1:8080/posts
```

Use the returned `Location` path to read, update, or delete that post. Run the tests from this directory with `go test ./...`.
