# ADR 0002: Go with the Standard Library for HTTP

- Status: Accepted
- Date: 2026-12-28

## Context
The brief allows Node.js with TypeScript or Go for the backend. The API has six endpoints, and its hard part is many buyers acting at once.

## Decision
Go, using `net/http` without a web framework. Its router matches methods and path parameters, which is all this API needs.

## Consequences
- Concurrency is part of the language, and `go test -race` finds data races in our own code.
- Each program is one file to deploy, and the Docker image is small.
- Request validation is written by hand.
- The frontend uses TypeScript, so types are not shared between the two.

## Alternatives considered
- Node.js with TypeScript: rejected. It would share types with the frontend, but Go fits the concurrent work better.
- Gin, Echo or Chi: rejected. They add a dependency for features this API does not use.
