# Security Policy

## Supported Versions

We actively support the following versions of AgentArea with security updates:

| Version                 | Supported          |
| ----------------------- | ------------------ |
| Latest release and `main` | :white_check_mark: |
| Older releases          | :x:                |

Fixes ship on `main` first and in the next release; there are no backports to older releases.

## Reporting a Vulnerability

We take the security of AgentArea seriously. If you believe you have found a security vulnerability, please report it to us as described below.

### How to Report

**Please do not report security vulnerabilities through public GitHub issues.**

Instead, report them privately through GitHub:
**[Report a vulnerability](https://github.com/agentarea/agentarea/security/advisories/new)**.
Only the maintainers see the report, and we discuss and fix it there.

If you cannot use GitHub, email **security@agentarea.ai**.

### What to Include

Please include the following information in your report:

- Type of issue (e.g. buffer overflow, SQL injection, cross-site scripting, etc.)
- Full paths of source file(s) related to the manifestation of the issue
- The location of the affected source code (tag/branch/commit or direct URL)
- Any special configuration required to reproduce the issue
- Step-by-step instructions to reproduce the issue
- Proof-of-concept or exploit code (if possible)
- Impact of the issue, including how an attacker might exploit the issue

### Response Timeline

We will acknowledge receipt of your vulnerability report within 48 hours and will send you regular updates about our progress. If you have not received a response to your email within 48 hours, please follow up to ensure we received your original message.

### Disclosure Policy

We follow the principle of coordinated disclosure:

1. **Report received**: We acknowledge your report within 48 hours
2. **Initial assessment**: We assess the vulnerability within 5 business days
3. **Fix development**: We work on a fix (timeline depends on complexity)
4. **Fix testing**: We thoroughly test the fix
5. **Release**: We release the fix and publish a security advisory
6. **Public disclosure**: After users have had time to update (typically 7-14 days)

### Scope

The following are considered in scope for security reports:

- **AgentArea Core API**: Authentication, authorization, data validation
- **MCP Server Management**: Server isolation, privilege escalation
- **Agent Execution**: Code injection, sandbox escapes
- **Data Storage**: SQL injection, data leakage
- **Frontend**: XSS, CSRF, authentication bypass
- **Infrastructure**: Container escapes, secrets exposure

### Out of Scope

The following are generally considered out of scope:

- Denial of service attacks
- Social engineering attacks
- Physical attacks
- Issues in third-party dependencies (please report to the respective maintainers)
- Issues requiring physical access to the server
- Issues in development/testing environments

### Security Best Practices

When deploying AgentArea, please follow these security best practices:

#### Production Deployment

- Use HTTPS/TLS for all communications
- Keep all dependencies up to date
- Use strong, unique passwords and API keys
- Restrict egress from the backend, worker and event-service: they call addresses workspace members set, and AgentArea expects your cloud network (or the chart's `platformNetworkPolicy`) to block the cloud metadata endpoint and private ranges for them. See [Configure networking and ingress](https://docs.agentarea.ai/self-host/networking)
- Restrict who reaches the internal services. OpenFGA, Temporal and the Kratos and Hydra admin APIs answer anyone who can connect: whoever writes the authorization graph or calls the identity admin API can act as anyone. Admit only AgentArea's own components with network policies, and set OpenFGA's preshared key together with `AGENTAREA_AUTHZ_FGA_API_TOKEN`
- Enable audit logging
- Regularly backup your data
- Use a Web Application Firewall (WAF)
- Implement rate limiting
- Use container security scanning

#### Environment Configuration

- Never commit secrets to version control
- Use environment variables or secret management systems
- Rotate API keys and tokens regularly
- Use least-privilege access principles
- Enable database encryption at rest
- Configure proper network segmentation

#### MCP Server Security

- Run MCP servers in isolated containers
- Use read-only file systems where possible
- Implement resource limits (CPU, memory, network)
- Validate all inputs from MCP servers
- Use secure communication channels
- Regularly audit MCP server permissions

### Security Features

AgentArea includes several built-in security features:

- **Authentication**: JWT-based authentication with refresh tokens
- **Authorization**: Relationship-based access control (ReBAC), scoped per workspace
- **Input Validation**: Comprehensive input sanitization and validation
- **Rate Limiting**: API rate limiting to prevent abuse
- **Audit Logging**: Comprehensive audit trails for all actions
- **Secrets Management**: Integration with external secret management systems
- **Container Security**: Secure container configurations and isolation

### Vulnerability Disclosure

When we release security fixes, we will:

1. Publish a security advisory on GitHub
2. Update our documentation with security recommendations
3. Notify users through our communication channels
4. Credit the reporter (if desired) in our security advisory

### Rewards

We do not run a paid bug bounty program. We credit every reporter on the
published GitHub security advisory and in the acknowledgments below, and request
a CVE where one applies.

### Contact

For any security-related questions or concerns, please contact:

- **GitHub**: [private vulnerability reporting](https://github.com/agentarea/agentarea/security/advisories/new)
- **Email**: security@agentarea.ai

### Acknowledgments

We would like to thank the following security researchers for their responsible disclosure of vulnerabilities:

- (This section will be updated as we receive and address security reports)

---

**Note**: This security policy is subject to change. Please check this document regularly for updates.