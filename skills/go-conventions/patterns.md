# Common Go Patterns

## Error handling
Use early returns. Never use else after a return.

```go
// Good
if err != nil {
    return err
}
// continue with happy path

// Bad
if err != nil {
    return err
} else {
    // happy path
}
```

## Constructor pattern
Use `New` functions that return concrete types. Set defaults in the constructor.

## Interface design
Accept interfaces, return structs. Keep interfaces small (1-2 methods).
