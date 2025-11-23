# Doltejo Development Guide

## Git Workflow

We use Git to track all development work on Doltejo. This document outlines our conventions and best practices.

### Repository Structure

```
doltejo/
├── doltejo/                 # Main application code
│   ├── cmd/doltejo/         # Application entry point
│   ├── internal/            # Internal packages
│   │   ├── auth/           # Authentication service
│   │   ├── database/       # Database utilities
│   │   ├── dolt/           # Dolt integration & security
│   │   └── web/            # Web server & handlers
│   ├── web/templates/       # HTML templates
│   ├── data/               # Runtime data (gitignored)
│   └── *.go, *.mod, etc.   # Go project files
├── reference/               # External reference repos (submodules)
│   ├── dolt-workbench/     # DoltHub's web interface
│   └── forgejo/            # Git forge reference
├── automation-tools/        # Development automation scripts
└── archive/                # Experimental work (gitignored)
```

### Commit Message Format

Use descriptive commit messages following this pattern:

```
<type>: <description>

[optional body]

[optional footer]
```

**Types:**
- `feat`: New feature
- `fix`: Bug fix  
- `security`: Security improvement
- `refactor`: Code refactoring
- `test`: Adding or updating tests
- `docs`: Documentation changes
- `chore`: Maintenance tasks

**Examples:**
```bash
git commit -m "fix: remove unsupported --porcelain flag from dolt status"

git commit -m "security: enhance SQL injection detection

- Add information_schema blind injection detection
- Improve string literal parsing to reduce false positives
- Add time-based injection function detection (SLEEP, BENCHMARK)
- Update regex patterns to be case-insensitive"

git commit -m "feat: implement working area state normalization

The new normalization system converts dolt status output to a structured
format that handles various status message variations consistently.

Closes #123"
```

### Branching Strategy

- `main`: Production-ready code
- `feature/<name>`: New features
- `fix/<name>`: Bug fixes
- `security/<name>`: Security improvements

### Security-First Development

Since Doltejo is a database collaboration platform handling potentially sensitive data:

1. **All security changes must include tests**
2. **Run the security test suite before committing:**
   ```bash
   cd doltejo && go test ./internal/dolt -run="Security|EdgeCase" -v
   ```
3. **Document security implications in commit messages**
4. **Never commit secrets, API keys, or sensitive data**

### Testing Requirements

Before pushing commits:

```bash
# Run all tests
cd doltejo && go test ./...

# Run security-specific tests
go test ./internal/dolt -run="TestSecurityBypass|TestEdgeCaseQueries" -v

# Build and verify server starts
go build -o doltejo ./cmd/doltejo
timeout 5 ./doltejo  # Should start without errors
```

### Submodules

Reference repositories are included as submodules:

```bash
# Initialize submodules (first time)
git submodule update --init --recursive

# Update submodules to latest
git submodule update --remote

# Add new reference repository
git submodule add <repo-url> reference/<name>
```

### Database Development

- Test databases are created in `doltejo/data/databases/` (gitignored)
- Use the included test database setup for consistent testing
- Never commit actual database files - they should be generated during testing

### Release Process

1. Ensure all tests pass
2. Update version numbers
3. Create release notes documenting:
   - Security improvements
   - New features
   - Breaking changes
   - Bug fixes
4. Tag release: `git tag -a v1.0.0 -m "Release v1.0.0"`

### Code Quality

- Run `go fmt` before committing
- Use meaningful variable names
- Document security-critical functions
- Follow Go conventions and idioms
- Keep functions focused and testable

### Getting Help

- Check existing issues and documentation
- Review test cases for examples
- Refer to reference implementations in `reference/` submodules
- Security questions should be discussed carefully and documented thoroughly

---

Remember: Doltejo is a security-focused database collaboration platform. Every change should be evaluated for its security implications.