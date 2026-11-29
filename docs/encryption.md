# Variable Encryption Specification

## 1. Overview

Yily stores sensitive secrets (API keys, tokens, credentials) in the `VariableVersion.Value` column. To ensure zero plaintext secrets at rest, all values must be encrypted using the application's `YILY_MASTER_KEY` before being written to SQLite.

This specification defines the encryption scheme used by Yily to protect secrets at rest.

---

## 2. Technical Specifications

| Parameter | Specification | Rationale |
| :--- | :--- | :--- |
| **Algorithm** | **AES-256-GCM** (AEAD) | Industry-standard authenticated encryption. Hardware-accelerated (AES-NI) in Go's `crypto/cipher`. |
| **Master Key** | `YILY_MASTER_KEY` (32 bytes) | 256-bit cryptographically secure key loaded from the environment. |
| **Nonce** | 12 bytes (96 bits) | Cryptographically random (`crypto/rand`), generated independently for each encryption. Nonce reuse with the same key must never occur. |
| **AAD** | `yily:<variable_id>:<version>` | Additional Authenticated Data binding ciphertext to its variable and version. |
| **Storage Format** | `v1:<nonce_b64>:<ciphertext_b64>` | Self-contained envelope with a scheme version prefix for seamless future migrations. |

---

## 3. Storage Format

Encrypted secrets are stored as a single serialized string in `VariableVersion.Value`:

```text
v1:<base64_nonce>:<base64_ciphertext_and_tag>
```

### Components:
* **`v1`**: The encryption envelope schema version.
* **`<base64_nonce>`**: Standard Base64 representation of the 12-byte random nonce.
* **`<base64_ciphertext_and_tag>`**: Standard Base64 representation of the encrypted payload and its 16-byte authentication tag.

The version prefix is validated **before** the nonce and ciphertext are decoded.
`Decrypt` accepts only `v1`; an envelope carrying any other prefix — a future
`v2`, an empty prefix, or a corrupted prefix such as `xv1` — is rejected with
`ErrUnsupportedVersion`. This is deliberate: when a future release introduces a
new scheme, older releases must fail closed instead of silently mis-decoding a
value they do not understand.

---

## 4. Security Guarantees

1. **Confidentiality**: The plaintext cannot be decrypted without the `YILY_MASTER_KEY`.
2. **Integrity**: Any modification to the ciphertext, nonce, or authentication tag causes decryption to fail.
3. **Context Binding**: The ciphertext is cryptographically bound to its variable ID and version via AAD. Swapping ciphertext between different variables or versions in SQLite causes decryption to fail.

---

## 5. Encryption Lifecycle & Timing

To construct the deterministic AAD, `variable_id` and `version` must be determined **before** encryption occurs:

```text
1. Determine VariableID (id.ID) and Version (int)
       ↓
2. Build AAD: "yily:<variable_id>:<version>"
       ↓
3. Generate 12-byte random Nonce
       ↓
4. AES-256-GCM Seal(nonce, plaintext, AAD)
       ↓
5. Format envelope: "v1:<nonce_b64>:<ciphertext_b64>"
       ↓
6. Persist to VariableVersion.Value in SQLite
```

---

## 6. Proposed Go Package API

A dedicated package `server/internal/crypto` using standard library primitives (`crypto/aes`, `crypto/cipher`, `crypto/rand`):

```go
package crypto

import "github.com/yannick2009/yily/internal/id"

// Encrypt encrypts a secret value using AES-256-GCM with contextual AAD.
// masterKey must be exactly 32 bytes.
func Encrypt(plaintext string, masterKey []byte, variableID id.ID, version int) (string, error)

// Decrypt authenticates and decrypts an encrypted payload using AES-256-GCM.
// masterKey must be exactly 32 bytes.
func Decrypt(payload string, masterKey []byte, variableID id.ID, version int) (string, error)
```

---

## 7. Next Steps

1. Implement `server/internal/crypto` with unit tests covering:
   - Successful encryption and decryption round-trip.
   - Key length validation (must be exactly 32 bytes).
   - Corrupted ciphertext or modified nonce detection.
   - AAD mismatch detection (wrong variable ID or wrong version).
   - Malformed envelope handling.
2. Integrate encryption and decryption into `VariableService`.
3. Ensure plaintext secrets are never persisted, cached, or logged.
