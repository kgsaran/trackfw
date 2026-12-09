# Zeus — fim: trackfw serve sem home exposto, sem CORS e com Host validado (REQ-2026-11-23)

- **Agente:** zeus-tf (trackfw_architect)
- **Branch:** fix/trackfw-serve-expoe-caminho-absoluto-de-adr-global · **PR:** #717 (rascunho; CI 24/24 verde)
- **Decisão:** ADR-2026-12-08.
  - D1: o id do ADR global sai como `~/...`.
  - D2: o drawer só serve um id enumerado.
  - D3: sem CORS.
  - D4: o cabeçalho `Host` é validado.
- **Escopo ampliado pelo KG em 2026-12-08:** CORS e `Host` (R1 e R4 da Wave 0) entraram nesta REQ.
- **Fora do escopo:** o SRI do Tailwind. A causa é outra, medida na Wave 0, e a omissão é intencional.
- **Waves:**
  - Wave 0: Hades.
  - Wave 1: ML-1A e ML-1B.
  - Wave 2: red team e qualidade. Geraram os corretivos ML-2C e ML-2D. O M-05 foi corrigido em vez de ficar residual,
    e o F6 é a mesma causa no Windows.
  - Wave 3: `make quality` rc=0 e CI verde.
- **Residuais:**
  - um `adr_dir` absoluto fora do home mantém o caminho;
  - o `/api/file` serve a subárvore local, alcançável só pela mesma origem.
- **Vault:** `serve-home-tem-duas-fontes-e-adr-dir-no-home-exige-filtro-de-alvo-2026-12-08`.
- **Desvio:** o classificador negou o push e o PR enquanto o KG não tinha pedido o PR. Depois do "sim" do KG, rodou.
- **Pendente:**
  - o KG tira o PR do rascunho e faz o merge;
  - depois, o fechamento: REQ Done e roadmap em `done/`.
