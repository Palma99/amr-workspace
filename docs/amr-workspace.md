# Workspace structure
This workspace solve the problem of working with multiple repositories by providing a structured environment for agent development. It allows developers to easily manage and navigate through different agents and their respective repositories.

The coding agent will be running in a workspace that is structured as follows:
```
amr-workspace/
├── .agents/                # Contains the code for the agents such as skills and tools
├── docs/                  # Contains documentation for the workspace and agents
├── config.toml             # Workspace configuration file
├── agents.custom.md       # Optional versioned team instructions
├── AGENTS.md              # Generated local index; ignored by Git
└── repositories/          # Contains the repositories for the agents
    ├── repo1/             
    ├── repo2/             
    └── ...
```

## Create a new workspace
Once installed you can create a new workspace by running the following command:
```
amr-workspace create <workspace-name>
```

This will create a new directory with the specified workspace name and initialize the necessary structure for agent development.

Once the workspace is created, you can run the following command to add repositories to the workspace:
```
amr-workspace add <repository-url>
```