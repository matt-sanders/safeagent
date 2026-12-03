# =======================
# INTRO
# =======================
# Most of this is taken from Claude-Code's devcontainer setup
# See https://github.com/anthropics/claude-code/tree/main/.devcontainer
# We've customised this somewhat to be more suitable to our environment

FROM buildpack-deps:trixie

ENV CLAUDE_CONFIG_DIR=/claude

# Install dependencies
RUN apt-get update && apt-get install -y --no-install-recommends \
  less \
  git \
  sudo \
  curl \
  fzf \
  zsh \
  unzip \
  zip \
  gnupg2 \
  gh \
  vim \
  python3 \
  python3-pip \
  python3-venv \
  wget \
  jq \
  && apt-get clean && rm -rf /var/lib/apt/lists/*

# Add our user with restricted privileges
ARG USERNAME=developer
RUN groupadd --gid 1000 $USERNAME \
  && useradd --uid 1000 --gid $USERNAME --shell /bin/bash --create-home $USERNAME

# Persist bash history.
RUN SNIPPET="export PROMPT_COMMAND='history -a' && export HISTFILE=/commandhistory/.bash_history" \
  && mkdir /commandhistory \
  && touch /commandhistory/.bash_history \
  && chown -R $USERNAME /commandhistory

# Create the Claude config directory
RUN mkdir $CLAUDE_CONFIG_DIR && chown $USERNAME $CLAUDE_CONFIG_DIR

# Install git-delta to help Claude display diffs
ARG GIT_DELTA_VERSION=0.18.2
RUN ARCH=$(dpkg --print-architecture) && \
  wget "https://github.com/dandavison/delta/releases/download/${GIT_DELTA_VERSION}/git-delta_${GIT_DELTA_VERSION}_${ARCH}.deb" && \
  sudo dpkg -i "git-delta_${GIT_DELTA_VERSION}_${ARCH}.deb" && \
  rm "git-delta_${GIT_DELTA_VERSION}_${ARCH}.deb"

# Switch to user
USER $USERNAME

ENV SHELL=/bin/zsh

# Set the default editor and visual
ARG DEFAULT_EDITOR=vim
ENV EDITOR=$DEFAULT_EDITOR
ENV VISUAL=$DEFAULT_EDITOR

# setup ZSH and set theme etc
ARG ZSH_IN_DOCKER_VERSION=1.2.0
RUN sh -c "$(wget -O- https://github.com/deluan/zsh-in-docker/releases/download/v${ZSH_IN_DOCKER_VERSION}/zsh-in-docker.sh)" -- \
  -p git \
  -p fzf \
  -a "source /usr/share/doc/fzf/examples/key-bindings.zsh" \
  -a "source /usr/share/doc/fzf/examples/completion.zsh" \
  -a "export PROMPT_COMMAND='history -a' && export HISTFILE=/commandhistory/.bash_history" \
  -x

# Install python UV dependency
RUN curl -LsSf https://astral.sh/uv/install.sh | sh
ENV PATH="/home/$USERNAME/.local/bin:${PATH}"

# Claude Code isn't installed in the image. safeagent installs it into a host
# folder shared by every Session (mounted at ~/.local/share/claude) when it
# builds an Image, so Claude's auto-updates persist. The entrypoint points
# ~/.local/bin/claude at the newest installed version on every start.
RUN mkdir -p /home/$USERNAME/.local/share/claude
COPY --chmod=755 entrypoint.sh /usr/local/bin/safeagent-entrypoint

# Install NVM
ARG NVM_VERSION=0.40.4
RUN curl -o- https://raw.githubusercontent.com/nvm-sh/nvm/v${NVM_VERSION}/install.sh | PROFILE=/home/$USERNAME/.zshrc bash

# Install node & yarn
# nvm only adds node to PATH when nvm.sh is sourced (from .zshrc), which RUN
# steps never do. So we link the default version to a fixed path and put that
# on PATH, letting Stack and Profile fragments use node/npm/npx directly, as
# any user. A fragment that changes nvm's default version should re-point the
# link: ln -sfn "$(dirname "$(dirname "$(nvm which default)")")" "$NVM_DIR/current"
ARG NODE_VERSION=lts
ENV NVM_DIR=/home/$USERNAME/.nvm
RUN bash -c "source $NVM_DIR/nvm.sh && nvm install $NODE_VERSION && npm install --global yarn \
  && ln -sfn \"\$(dirname \"\$(dirname \"\$(nvm which default)\")\")\" $NVM_DIR/current"
ENV PATH="$NVM_DIR/current/bin:${PATH}"

# Install pnpm
RUN wget -qO- https://get.pnpm.io/install.sh | ENV="$HOME/.zshrc" SHELL="$(which sh)" sh -

# Package caches. Sessions mount their Stack's cache volume at ~/.cache, so
# installs in a fresh worktree come mostly from the cache. yarn, uv and pip
# already cache there; point npm's cache and pnpm's store there too.
ENV npm_config_cache=/home/$USERNAME/.cache/npm
RUN mkdir -p /home/$USERNAME/.cache /home/$USERNAME/.config/pnpm \
  && echo "store-dir=/home/$USERNAME/.cache/pnpm/store" >> /home/$USERNAME/.config/pnpm/rc

# {{STACK_EXTENSIONS}}

# {{PROFILE_EXTENSIONS}}

ENTRYPOINT ["/usr/local/bin/safeagent-entrypoint", "/bin/zsh"]
