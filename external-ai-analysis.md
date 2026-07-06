To analyze a TypeScript import graph for coupling, you’re essentially treating your codebase as a **directed graph** where nodes are files and edges represent `import` statements. The goal is to measure how tightly connected and interdependent files are, because **high coupling means a change in one file is likely to force changes in many others**, making the code hard to maintain, test, and evolve.

Below I’ll break down what high coupling looks like, which graph algorithms expose it, how to interpret the numbers, and when it becomes “too bad”.

---

## 1. What Does “High Coupling” Mean in This Graph?

- **Efferent coupling (Ce)** – number of files a given file *imports* (out-degree). High Ce means the file knows too much about the rest of the system; changing any of those dependencies can break it.
- **Afferent coupling (Ca)** – number of files that *import* this file (in-degree). High Ca means the file is a “dependency magnet”; changing it can break many other files.
- **Cyclic coupling** – groups of files that import each other directly or indirectly (cycles). The whole cycle must be understood, tested, and often released together.
- **Transitive coupling** – A may import B, B imports C, so A is indirectly coupled to C. The deeper these chains, the harder it is to reason about impact.
- **Structural coupling** – files from one “logical” component frequently import files from another, violating intended boundaries.
- **Centrality** – some files act as hubs through which many dependency paths run; they become single points of failure.

**High coupling is almost never about a single magic number.** It’s about the **density of connections, the presence of cycles, the violation of layering, and the concentration of responsibility**. A file with Ce=30 that only imports utility helpers might be fine, while a file with Ce=8 that imports from unrelated domains is a disaster.

---

## 2. Directed Graph Algorithms & Metrics That Expose Coupling

Here are the most effective algorithms, from simple to advanced, that you can apply to your TS import graph.

### 2.1 Basic Node-Level Metrics (start here)

| Metric | Algorithm | What it tells you |
|--------|-----------|-------------------|
| **In-degree (Ca)** | Count incoming edges | How many files depend on this file. High → hard to change (rigidity). |
| **Out-degree (Ce)** | Count outgoing edges | How many files this file depends on. High → fragile, too many responsibilities. |
| **Instability (I)** | `I = Ce / (Ce + Ca)` | Ranges 0–1. 0 = stable (many depend on me), 1 = unstable (I depend on many). Values > 0.7 are considered “too unstable”; values < 0.3 are “too rigid” (hard to change). |
| **PageRank** | Iterative link-analysis | Identifies “important” nodes that are imported by many important files. High PageRank files are architectural keystones – coupling to them affects the whole graph. |

**Implementation tip:** Compute these with a simple script (Python + NetworkX, or even a TS script if you have the graph). For example, using NetworkX:

```python
import networkx as nx
G = nx.DiGraph()
# add edges: G.add_edge("B.ts", "A.ts") means B imports A

for node in G.nodes():
    ce = G.out_degree(node)
    ca = G.in_degree(node)
    I = ce / (ce + ca) if (ce + ca) > 0 else 0
    pagerank = nx.pagerank(G)[node]
```

### 2.2 Cycle Detection – Strongly Connected Components (SCC)

A **strongly connected component** is a maximal set of nodes where each node can reach every other node following import directions. In a TS project, this means a set of files that all import each other (possibly via multiple hops). **Cyclic dependencies are a primary symptom of high coupling.**

- Algorithm: **Tarjan’s** or **Kosaraju’s** SCC algorithm (both linear time).  
- What to look for: SCCs with size ≥ 2. Even a 2‑file cycle is a smell; larger cycles are a serious maintainability risk.

**Interpretation threshold:**  
- One 2‑file cycle in an isolated utility might be tolerable.  
- A cycle spanning 5+ files that crosses folder/component boundaries is **bad**.  
- If 20% or more of your files belong to non‑trivial SCCs, the codebase has a structural coupling problem.

### 2.3 Community Detection – Finding Tightly Coupled Clusters

You can use **community detection** on the undirected version of the graph to discover groups of files that are more densely connected internally than to the rest. This reveals **actual modules vs. intended folder structure**.

- Algorithm: **Louvain** or **Leiden** algorithm (fast, hierarchical).  
- How to read it: Overlay the detected communities on top of your folder/package boundaries. If a community mixes files from `domain/`, `infra/`, and `ui/`, you have **unintended high coupling across supposed layers**.

**Coupling metric after communities:**  
- **Modularity** (0 to 1): how well the partition separates the graph. Low modularity (< 0.3) suggests a tangled mess.  
- **Conductance / edges cut between communities**: the number of inter-community imports. High inter-community edges relative to intra-community edges mean you have high **external coupling**.

### 2.4 Dependency Depth and Transitive Impact

A single `import` hides a whole transitive chain. Files that sit at the end of long chains create **deep coupling**.

- Compute **transitive closure** for every node (all files directly or indirectly dependent on it).  
- Identify files with extremely high **reach** (number of files that eventually depend on it).  
- Conversely, compute **dependency depth** (longest path of imports) for a file – a file with depth 10 is coupled to the entire stack.

**Graph algorithm:** Use BFS/DFS to count reachable nodes. A heatmap of reach scores pinpoints the most “impactful” files.

### 2.5 Betweenness Centrality – Bridging Coupling

**Betweenness centrality** of a node measures how often it lies on the shortest paths between other nodes. A file with high betweenness centrality is a **bottleneck** – many dependency chains flow through it. Changing it sends shockwaves everywhere.

- This captures a different kind of coupling: not just raw import count, but *structural* coupling that glues unrelated parts of the graph together.  
- Files with high betweenness and high afferent coupling are architectural hazards.

### 2.6 Layering Violation Detection (if you have expected layers)

If you can annotate nodes with a layer (e.g., `infrastructure`, `domain`, `application`, `ui`), you can detect **illegal imports** (e.g., domain importing from ui). This is a direct measure of **illicit coupling**.

- Algorithm: After labeling nodes, count edges that go “backwards” against the allowed direction.  
- High number of layer violations is a clear sign that coupling has escaped the intended design.

---

## 3. How High Can Coupling Get Before It’s “Too Bad”?

There is no universal cutoff, but here are **evidence‑based heuristics** drawn from the work of Robert C. Martin, empirical studies, and industrial practice:

| Metric | Yellow zone (needs attention) | Red zone (actively harmful) |
|--------|-------------------------------|-----------------------------|
| **Efferent coupling (Ce)** per file | > 10–15 | > 30 (god file) |
| **Afferent coupling (Ca)** per file | > 20 | > 50 (too many dependants) |
| **Instability (I)** | < 0.3 or > 0.7 | < 0.1 or > 0.9 |
| **SCC size / percentage of files in cycles** | Any cycle of size ≥ 3; >10% of files in cycles | >20% of files in cycles; a single cycle >10 files |
| **Modularity** | < 0.4 | < 0.2 (complete tangle) |
| **Transitive reach** | File affects >15% of codebase | >30% |
| **Betweenness centrality** | Top 5% of nodes | Top 1% (single point of failure) |

**But context is everything.** A stable library (like a typings file) may legitimately have Ca=100 with Instability 0 – that’s fine as long as it truly changes rarely. The real “too bad” signal is when **coupling crosses boundaries that should be independent**, or when **modifications consistently ripple through an unexpectedly large part of the graph**.

> **Rule of thumb**: If you can’t draw a clear dependency flow diagram without a tangled hairball, coupling is too high.

---

## 4. Practical Workflow to Analyze Your TS Graph

1. **Generate the graph** – use tools like [`madge`](https://github.com/pahen/madge), [`dependency-cruiser`](https://github.com/sverweij/dependency-cruiser), or write a custom script with the TypeScript compiler API to dump edges.
2. **Import into a graph library** (NetworkX in Python or `graphology` in JS) and run:
   - `tarjan` / `stronglyConnectedComponents`
   - `pagerank`
   - `community detection` (Louvain)
   - `compute instability` for each node
   - `transitive_closure` or BFS to measure reach
   - `betweenness_centrality`
3. **Visualize** – create a force‑directed layout, colour by community, size by betweenness, and highlight cycles in red. This often makes hotspots immediately obvious.
4. **Set thresholds** – write a lint rule that fails builds if, for instance, a new file introduces a cycle crossing folder boundaries, or has I > 0.8 and is inside a critical package.
5. **Prioritize refactoring** – start with the nodes that have both high afferent coupling and belong to large SCCs, then tackle high betweenness bridges.

---

## 5. Summary of Algorithms to Use (Cheat Sheet)

| Problem | Algorithm(s) | What to Look For |
|---------|---------------|-------------------|
| **Simple direct coupling** | In/Out degree, Instability I | Nodes with extreme Ce, Ca, or I values |
| **Cyclic coupling** | Tarjan/Kosaraju SCC | Components of size ≥ 2, total files in cycles |
| **Hidden importance** | PageRank, Betweenness Centrality | Top‑N keystone files |
| **Module cohesion vs. coupling** | Louvain/Leiden community detection, Modularity | Communities that don’t match expected architecture; high inter-community edges |
| **Transitive propagation** | BFS/DFS reachability, longest path | Files that affect huge portions of the codebase |
| **Layer violations** | Coloured graph + edge direction check | Backward imports against allowed dependency rules |

Start with Instability and SCCs – they give you the biggest bang for your buck. From there, layer on PageRank and community detection to refine your understanding.

High coupling isn’t just a number; it’s about how the dependencies **align with the way your system needs to evolve**. The algorithms above turn that intuition into quantifiable, trackable metrics.
