# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

ARG builder_image

FROM ${builder_image} AS builder

# GOPROXY must be passed by the build driver (see Makefile docker-build).
ARG goproxy=https://proxy.golang.org
ENV GOPROXY=${goproxy}

# Corporate root CA: only applied when Makefile sets SSLFWD_TRUST_BUNDLE to an existing PEM
# and passes INSTALL_TRUST_BUNDLE=1 (see .docker-ca-context/ staging).
ARG INSTALL_TRUST_BUNDLE=0
COPY .docker-ca-context/sslfwd-trust-bundle.pem /tmp/sslfwd-trust-bundle.pem
RUN if [ "$INSTALL_TRUST_BUNDLE" = "1" ]; then \
        apt-get update && apt-get install -y --no-install-recommends ca-certificates \
        && cp /tmp/sslfwd-trust-bundle.pem /usr/local/share/ca-certificates/sslfwd-trust-bundle.crt \
        && update-ca-certificates \
        && rm -rf /var/lib/apt/lists/*; \
    fi \
    && rm -f /tmp/sslfwd-trust-bundle.pem

WORKDIR /workspace

COPY go.mod go.mod
COPY go.sum go.sum
RUN --mount=type=cache,target=/root/.local/share/golang \
    --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY ./ ./
RUN rm -rf /workspace/.docker-ca-context

ARG package=.
# TARGETARCH is set per platform by BuildKit (buildx). Makefile passes --build-arg ARCH=... for single-arch builds.
ARG TARGETARCH
ARG ARCH=$TARGETARCH
ARG LDFLAGS
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.local/share/golang \
    CGO_ENABLED=0 GOOS=linux GOARCH=${ARCH} go build -ldflags "${LDFLAGS} -extldflags '-static'" -o manager ${package}

FROM gcr.io/distroless/static:nonroot
WORKDIR /
# Runtime TLS trust store matches builder (includes corporate CA when INSTALL_TRUST_BUNDLE=1).
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /workspace/manager .
USER 65532
ENTRYPOINT ["/manager"]
