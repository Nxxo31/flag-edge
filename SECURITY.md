# Security Policy

## Supported Versions

| Version | Supported          |
| ------- | ------------------ |
| v1.x    | :white_check_mark: |
| < v1    | :x:                |

## Reporting a Vulnerability

If you discover a security vulnerability within Flag Edge, please follow these steps:

### For GitHub Users

1. **Do NOT** open a public GitHub issue for security vulnerabilities.
2. Go to the [Security tab](https://github.com/Nxxo31/flag-edge/security/advisories/new) of the repository.
3. Click "Report a vulnerability".
4. Fill out the vulnerability report form with as much detail as possible.

### What to Include

When reporting, please include:

- Type of vulnerability (e.g., SQL injection, XSS, authentication bypass)
- Full paths of source file(s) related to the vulnerability
- Location of the affected source code (tag/commit/direct link)
- Step-by-step instructions to reproduce the issue
- Proof-of-concept or exploit code (if possible)
- Impact assessment of the vulnerability

### Response Timeline

- **Initial Response**: Within 24-48 hours
- **Assessment**: Within 1 week
- **Fix Development**: Varies based on complexity
- **Disclosure**: After fix is available

## Security Best Practices

When deploying Flag Edge in production:

1. **Set a strong API key** via `FLAGEDGE_API_KEY` environment variable
2. **Use HTTPS** in production environments
3. **Restrict network access** to the server appropriately
4. **Keep dependencies updated** regularly

## Known Limitations

- Memory storage is for development only; use Redis or Postgres for production
- No built-in rate limiting in MVP V1 (consider using a reverse proxy)
- SDK-to-server communication should be over TLS in production

Thank you for helping keep Flag Edge and its users safe!