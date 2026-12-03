# The Git host of the adoption kind scenarios: tests/acceptance/kind/gitserver
# (built on the host, static) in the pinned alpine/git image, whose git runs
# `git http-backend`. adoption-lib.sh git_server_up builds and loads it.
FROM alpine/git:v2.49.1@sha256:c0280cf9572316299b08544065d3bf35db65043d5e3963982ec50647d2746e26
COPY gitserver /usr/local/bin/gitserver
RUN mkdir -p /srv/git
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/gitserver"]
