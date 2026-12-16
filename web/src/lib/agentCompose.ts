import type { AgentControlDirection } from "./api";

export const AGENT_IMAGE = "ghcr.io/omidfarhang/status-omid-dev/agent";
export const AGENT_COMPOSE_FILE = "docker-compose.yml";
export const AGENT_ENV_FILE = ".env";

type AgentComposeOptions = {
  baseURL: string;
  direction: AgentControlDirection;
  controlListen?: string;
  imageTag: string;
} & ({ mode: "install" | "rotate"; token: string } | { mode: "update" });

export function agentCompose(options: AgentComposeOptions) {
  const { baseURL, direction, controlListen = "0.0.0.0:8091", imageTag, mode } = options;
  const inbound = direction === "main_to_agent";
  const image = `${AGENT_IMAGE}:${imageTag}`;
  const config = `services:
  agent:
    image: ${image}
    container_name: status-agent
    restart: unless-stopped
    env_file: ${AGENT_ENV_FILE}
    ports:
${inbound ? '      - "127.0.0.1:8091:8091"\n' : ""}      - "127.0.0.1:8090:8090"
    volumes:
      - agent-data:/data
      - type: bind
        source: /proc/1/net/route
        target: /run/status-host-route
        read_only: true
        bind:
          create_host_path: false
      # For automatic detection when IPv6 is enabled on the host:
      # - type: bind
      #   source: /proc/1/net/ipv6_route
      #   target: /run/status-host-ipv6-route
      #   read_only: true
      #   bind:
      #     create_host_path: false
    cap_add:
      - NET_RAW

volumes:
  agent-data:
    external: true
    name: status-agent-data
`;
  const quote = (value: string) => `'${value.replaceAll("'", "\\'")}'`;
  const env = [
    inbound ? `STATUS_CONTROL_LISTEN=${quote(controlListen)}` : `STATUS_URL=${quote(baseURL)}`,
    "DATA_DIR=/data",
    ...(mode === "update" ? [] : [`STATUS_TOKEN=${quote(options.token)}`]),
    "",
  ].join("\n");

  const compose = `docker compose -f ${AGENT_COMPOSE_FILE}`;
  const steps = [`chmod 600 ${AGENT_ENV_FILE}`, `${compose} pull`];
  if (mode === "install") {
    steps.push("docker volume create status-agent-data", `${compose} run --rm --no-deps --user root --entrypoint chown agent 65534:65534 /data`);
  } else {
    steps.push("docker volume inspect status-agent-data >/dev/null");
    if (mode === "update") {
      steps.push(
        `TOKEN=$(docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' status-agent | sed -n 's/^STATUS_TOKEN=//p')`,
        '[ -n "$TOKEN" ]',
        `printf 'STATUS_TOKEN=%s\\n' "$TOKEN" >> ${AGENT_ENV_FILE}`,
      );
    }
    steps.push("docker stop status-agent", "docker rm status-agent");
  }
  steps.push(`${compose} up -d`);
  return { config, env, command: steps.join(" &&\n") };
}
