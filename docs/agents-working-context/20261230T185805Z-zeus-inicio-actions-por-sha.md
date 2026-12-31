# Zeus — início: actions fixadas por SHA nos workflows gerados e deste repositório (#720)

- **Agente:** zeus-tf (trackfw_architect)
- **Branch:** fix/update-reverte-actions-fixadas-por-sha
- **REQ:** REQ-2026-12-30-o-update-reverte-actions-fixadas-por-sha-nos-workflows-gerados-e-os-templates-emitem-tag-mutavel
- **Decisão:** adendo de 2026-12-30 da ADR-2026-08-28.
  - D1: forma `@<sha40> # vX.Y.Z`.
  - D2: tabela única em Go.
  - D3: Dependabot mais teste de acoplamento entre a tabela e `.github/workflows/`.
  - D4: o `update` não preserva edição à mão.
- **Decisões do KG em 2026-12-30:** a opção 1 da issue; os workflows deste repositório entram no escopo.
- **Decisão minha, dita ao KG:** o mecanismo de atualização (D3). O KG não respondeu à pergunta 2.
- **Waves:**
  - Wave 0: Hades.
  - Wave 1: ML-1A (Ares, workflows e Dependabot), depois ML-1B (Apolo, tabela, templates e contratos), em sequência.
  - Wave 2: Hades e Hefesto.
  - Wave 3: fechamento.
- **Pendente:** despachar a Wave 0.
