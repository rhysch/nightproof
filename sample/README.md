# Changelog

Turn commit subjects into a Markdown release checklist.

```sh
go test ./...
go build ./cmd/notes
```

Run the checklist generator after building it.

```sh
echo "Fix timezone support" | ./changelog
```
