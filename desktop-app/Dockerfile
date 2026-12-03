FROM node:24-bookworm

RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    curl \
    ca-certificates \
    pkg-config \
    libssl-dev \
    libwebkit2gtk-4.1-dev \
    libxdo-dev \
    libayatana-appindicator3-dev \
    librsvg2-dev \
    patchelf \
    webkit2gtk-driver \
    xvfb \
    xauth \
    xdotool \
    && rm -rf /var/lib/apt/lists/*

ENV RUSTUP_HOME=/opt/rustup
ENV CARGO_HOME=/opt/cargo
ENV PATH="/opt/cargo/bin:${PATH}"

RUN curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs -o /tmp/rustup-init.sh \
    && sh /tmp/rustup-init.sh -y --profile minimal --default-toolchain 1.99.1 --component rustfmt \
    && rm /tmp/rustup-init.sh

RUN cargo install tauri-driver --version 2.1.0 --locked

# Use the same CLI release installers as the desktop UI workflow.
RUN curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/agent-sandbox/install.sh -o /tmp/install-agent-sandbox.sh \
    && curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/soft-factory/install.sh -o /tmp/install-software-factory.sh \
    && INSTALL_DIR=/usr/local/bin bash /tmp/install-agent-sandbox.sh \
    && INSTALL_DIR=/usr/local/bin bash /tmp/install-software-factory.sh \
    && rm /tmp/install-agent-sandbox.sh /tmp/install-software-factory.sh

WORKDIR /workspace
