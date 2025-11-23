# 🗄️ Doltejo - Database Collaboration Platform

**Doltejo** is a database collaboration platform that combines the power of [Dolt](https://www.dolthub.com) (version control for data) with a familiar Git-like collaboration interface. Think of it as "GitHub for databases" - where you can create, share, and collaborate on versioned databases with your team.

![Doltejo Demo](https://via.placeholder.com/800x400?text=Doltejo+Demo)

## 🚀 **What is Doltejo?**

Doltejo transforms database collaboration by bringing familiar version control concepts to data:

- **📊 Database Repositories**: Create and manage Dolt databases like Git repositories  
- **🔀 Data Pull Requests**: Propose and review schema and data changes
- **👥 Team Collaboration**: Share databases with teams and manage access permissions
- **📈 Version History**: Track every change with full commit history and branching
- **🔍 SQL Interface**: Query your data with a powerful web-based SQL editor
- **🔄 Data Diffs**: Visualize changes to your data over time

## ✨ **Features**

### **Core MVP Features**
- [x] User authentication and authorization (JWT-based)
- [x] Create and manage Dolt databases
- [x] Database dashboard with search and filtering
- [x] Basic table browsing and data viewing
- [x] Commit history visualization
- [x] Public/private database sharing
- [x] Responsive web interface with Tailwind CSS
- [x] Docker containerization support

### **Coming Soon (Phase 2)**
- [ ] SQL query interface with syntax highlighting
- [ ] Data pull requests and review system
- [ ] Schema diff visualization
- [ ] Database branching and merging
- [ ] Real-time collaboration features
- [ ] Advanced access control and permissions

## 🏗️ **Architecture**

Doltejo is built with:

- **Backend**: Go with Gin web framework
- **Database**: SQLite for metadata + Dolt CLI for data operations
- **Frontend**: HTML templates with Tailwind CSS and Alpine.js
- **Authentication**: JWT tokens with bcrypt password hashing
- **Container**: Docker with multi-stage builds

```
┌─────────────────┐    ┌──────────────────┐    ┌─────────────────┐
│   Web Browser   │───▶│     Doltejo      │───▶│  Dolt Databases │
│  (Frontend UI)  │    │  (Go Backend)    │    │ (Version Ctrl)  │
└─────────────────┘    └──────────────────┘    └─────────────────┘
                              │
                              ▼
                       ┌──────────────────┐
                       │   SQLite DB      │
                       │  (User/Metadata) │
                       └──────────────────┘
```

## 🚀 **Quick Start**

### **Prerequisites**

- **Go 1.21+** - [Install Go](https://golang.org/doc/install)
- **Dolt** - [Install Dolt](https://github.com/dolthub/dolt#installation)
- **Docker** (optional) - [Install Docker](https://docs.docker.com/get-docker/)

### **Installation**

1. **Clone the repository**
   ```bash
   git clone https://github.com/your-org/doltejo.git
   cd doltejo/doltejo
   ```

2. **Set up development environment**
   ```bash
   make setup
   ```
   This will:
   - Install Go dependencies
   - Create `.env` from `.env.example`
   - Create data directories
   - Install development tools

3. **Verify Dolt is installed**
   ```bash
   make check-dolt
   ```

4. **Build and run**
   ```bash
   make run
   ```

5. **Open your browser**
   ```
   http://localhost:3000
   ```

### **Using Docker**

```bash
# Build Docker image
make docker-build

# Run with Docker
make docker-run
```

## 📋 **Usage Guide**

### **1. Create Account**
- Visit `http://localhost:3000`
- Click "Create Account"
- Fill in username, email, and password

### **2. Create Your First Database**
- Login to your dashboard
- Click "New Database"
- Enter database name and description
- Choose public/private visibility

### **3. Explore Your Database**
- Click on database name to view details
- Browse tables and schema information
- View commit history and changes
- Use SQL interface (coming in Phase 2)

### **4. Collaborate**
- Share database URL with team members
- Set database to public for open collaboration
- Track changes via commit history

## 🛠️ **Development**

### **Available Make Commands**

```bash
make help          # Show all available commands
make setup         # Complete development environment setup
make build         # Build the Doltejo binary
make run           # Build and run the server
make dev           # Run in development mode with auto-reload
make test          # Run all tests
make lint          # Run linter and code formatting
make docker-build  # Build Docker image
make clean         # Clean build artifacts
```

### **Project Structure**

```
doltejo/
├── cmd/doltejo/           # Main application entry point
├── internal/
│   ├── auth/              # Authentication service
│   ├── database/          # Database service (SQLite)
│   ├── dolt/              # Dolt CLI integration
│   └── web/               # Web handlers and routes
├── web/
│   ├── templates/         # HTML templates
│   └── static/            # Static assets (CSS, JS)
├── data/                  # Local data directory
├── Dockerfile            # Container configuration
├── Makefile              # Build automation
└── go.mod                # Go dependencies
```

### **Configuration**

Key environment variables in `.env`:

```bash
# Server
PORT=3000
GIN_MODE=debug

# Database paths
DATABASE_PATH=./data/doltejo.db
DOLT_DATA_PATH=./data/databases

# Security
JWT_SECRET=your-secret-key-here

# Application
APP_NAME=Doltejo
APP_URL=http://localhost:3000
```

## 🧪 **Testing**

```bash
# Run all tests
make test

# Run tests with coverage
make test-coverage

# Run linter
make lint

# Format code
make fmt
```

## 📊 **API Reference**

### **Authentication**
- `POST /login` - User login
- `POST /register` - User registration
- `GET /logout` - User logout

### **Databases**
- `GET /api/databases` - List user databases
- `POST /api/databases` - Create new database
- `GET /api/databases/:name` - Get database info
- `DELETE /api/databases/:name` - Delete database

### **Tables**
- `GET /api/databases/:name/tables` - List database tables
- `GET /api/databases/:name/tables/:table` - Get table data

### **Commits**
- `GET /api/databases/:name/commits` - Get commit history
- `POST /api/databases/:name/commit` - Create new commit

## 🚢 **Deployment**

### **Docker Production**

```bash
# Build production image
docker build -t doltejo .

# Run production container
docker run -d \
  -p 3000:3000 \
  -v /host/data:/app/data \
  -e JWT_SECRET=your-production-secret \
  --name doltejo \
  doltejo
```

### **Environment Setup**

For production deployment:

1. Set strong JWT secret
2. Use external database for metadata
3. Configure proper logging
4. Set up SSL/TLS termination
5. Configure backup strategy

## 🤝 **Contributing**

We welcome contributions! Here's how to get started:

1. **Fork the repository**
2. **Create a feature branch**
   ```bash
   git checkout -b feature/your-feature-name
   ```
3. **Make your changes**
4. **Run tests and linting**
   ```bash
   make test lint
   ```
5. **Commit your changes**
   ```bash
   git commit -m "Add your feature description"
   ```
6. **Push and create PR**

### **Development Guidelines**

- Follow Go best practices and idioms
- Write tests for new functionality
- Update documentation for API changes
- Use conventional commit messages
- Ensure all checks pass before submitting PR

## 📈 **Roadmap**

### **Phase 1 - MVP (✅ Complete)**
- [x] Basic authentication and user management
- [x] Database creation and listing
- [x] Table browsing interface
- [x] Commit history visualization
- [x] Docker containerization

### **Phase 2 - Collaboration (🚧 In Progress)**
- [ ] SQL query interface with syntax highlighting
- [ ] Data pull requests and review system
- [ ] Schema change proposals
- [ ] Advanced diff visualization
- [ ] Branch management interface

### **Phase 3 - Advanced Features (📅 Planned)**
- [ ] Real-time collaboration
- [ ] Advanced access control
- [ ] Data validation pipelines
- [ ] Integration with external tools
- [ ] Performance monitoring dashboard

### **Phase 4 - Enterprise (🔮 Future)**
- [ ] Multi-tenant support
- [ ] Advanced analytics
- [ ] Compliance and audit tools
- [ ] API marketplace
- [ ] Plugin ecosystem

## 📄 **License**

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## 🙏 **Acknowledgments**

- **[Dolt](https://www.dolthub.com)** - For the amazing version-controlled database engine
- **[Gin](https://gin-gonic.com)** - For the fast Go web framework  
- **[Tailwind CSS](https://tailwindcss.com)** - For the utility-first CSS framework
- **[Alpine.js](https://alpinejs.dev)** - For lightweight JavaScript reactivity

## 🐛 **Issues and Support**

- **Bug Reports**: [GitHub Issues](https://github.com/your-org/doltejo/issues)
- **Feature Requests**: [GitHub Discussions](https://github.com/your-org/doltejo/discussions)
- **Documentation**: [Wiki](https://github.com/your-org/doltejo/wiki)

## 📞 **Contact**

- **Project Maintainer**: [Your Name](mailto:your.email@example.com)
- **Community Discord**: [Join our Discord](https://discord.gg/your-invite)
- **Twitter**: [@DoltejoHQ](https://twitter.com/DoltejoHQ)

---

**⭐ Star this project** if you find it useful, and **🔔 watch** for updates!

Built with ❤️ for the data collaboration community.