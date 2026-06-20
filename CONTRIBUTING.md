# Contributing to Flag Edge

Thank you for your interest in contributing to Flag Edge!

## Development Setup

### Prerequisites

- Go 1.22 or later
- Git

### Getting Started

1. **Fork the repository** on GitHub
2. **Clone your fork locally**
   ```bash
   git clone https://github.com/Nxxo31/flag-edge.git
   cd flag-edge
   ```

3. **Install dependencies**
   ```bash
   go mod download
   ```

4. **Run tests to verify setup**
   ```bash
   make test
   ```

5. **Run the development server**
   ```bash
   make run-dev
   ```

## Workflow

### 1. Create a Branch

Create a feature branch from `main`:

```bash
git checkout -b feature/your-feature-name
# or
git checkout -b fix/your-bug-fix
```

### 2. Make Changes

- Follow Go idioms and `go fmt` formatting
- Add tests for new functionality
- Ensure all tests pass: `make test`

### 3. Commit Changes

Follow [Conventional Commits](https://www.conventionalcommits.org/):

```bash
git commit -m "feat: add new feature"
git commit -m "fix: resolve bug in evaluation"
git commit -m "docs: update API documentation"
```

### 4. Push Changes

```bash
git push origin feature/your-feature-name
```

### 5. Open a Pull Request

Open a PR against the `main` branch with:
- Clear description of changes
- Reference any related issues
-确保 tests pass

## Code Standards

- Run `make fmt` before committing
- Run `make vet` to catch issues
- All new code should include tests
- Follow Go naming conventions

## Testing

```bash
# Run all tests
make test

# Run tests with coverage
go test ./... -coverprofile=coverage.out
go tool cover -func=coverage.out
```

## Reporting Issues

- Use the [GitHub Issues](https://github.com/Nxxo31/flag-edge/issues)
- Check existing issues before creating a new one
- Include Go version, OS, and relevant logs

## License

By contributing, you agree that your contributions will be licensed under the MIT License.