package backend

func (n *NativeOwner) menu() KernelMenuDTO {
	item := func(id, shortcut string, enabled bool) KernelMenuItem {
		return KernelMenuItem{ID: id, Type: "normal", LabelKey: "menu." + id, Visible: true, Enabled: enabled, Accelerator: shortcut}
	}
	group := func(id string, items ...KernelMenuItem) KernelMenuItem {
		return KernelMenuItem{ID: id, Type: "submenu", LabelKey: "menu." + id, Visible: true, Enabled: true, Items: items}
	}
	ready := n.state.Selected != nil
	verified := ready && !n.state.Selected.Refreshing && n.current != nil
	_, repositoryPage := n.githubDestination("view-repository-on-github")
	_, branchPage := n.githubDestination("branch-on-github")
	stash := item("show-stashed-changes", "", ready)
	if workspace := n.state.Workspace; workspace != nil && workspace.Stash != nil && workspace.Stash.Selected {
		stash = item("hide-stashed-changes", "", ready)
	}
	quit := item("quit", "Ctrl+Q", true)
	quit.Role = "quit"
	role := func(id, shortcut string) KernelMenuItem {
		value := item(id, shortcut, true)
		value.Role = id
		return value
	}
	return KernelMenuDTO{Items: []KernelMenuItem{
		group("file", item("new-repository", "Ctrl+N", true), item("add-local-repository", "Ctrl+O", true), item("clone-repository", "Ctrl+Shift+O", true), item("discover-repositories", "", ready), item("fetch-all", "", ready), item("save-shelf", "", ready), item("show-shelves", "", ready), item("preferences", "Ctrl+,", true), quit),
		group("edit", role("undo", "Ctrl+Z"), role("redo", "Ctrl+Y"), role("cut", "Ctrl+X"), role("copy", "Ctrl+C"), role("paste", "Ctrl+V"), role("selectAll", "Ctrl+A"), item("find-in-file", "Ctrl+F", ready), item("replace-in-file", "Ctrl+H", ready), item("go-to-line", "Ctrl+G", ready), item("save-file", "Ctrl+S", ready), item("close-file", "Ctrl+W", ready)),
		group("view", item("show-changes", "Ctrl+1", ready), item("show-history", "Ctrl+2", ready), item("show-repository-list", "Ctrl+T", true), item("show-branches-list", "Ctrl+B", ready), item("show-worktrees-list", "", ready), item("show-filter", "Ctrl+Shift+L", ready), item("go-to-commit-message", "Ctrl+Alt+G", ready), item("all-actions", "Ctrl+Shift+P", true)),
		group("repository", item("fetch", "Ctrl+Shift+F", ready), item("pull", "Ctrl+Alt+P", ready), item("push", "Ctrl+P", ready), item("refresh", "Ctrl+R", ready),
			item("view-repository-on-github", "Ctrl+Shift+G", repositoryPage != ""), item("create-issue-in-repository-on-github", "Ctrl+I", repositoryPage != ""),
			item("open-working-directory", "Ctrl+Shift+E", ready), item("create-worktree", "", ready), item("stash-all-changes", "", ready), stash,
			item("discard-all-changes", "Ctrl+Shift+Backspace", verified && len(n.state.Selected.Files) > 0 && n.status.Operation == ""),
			item("recover-commit", "", ready), item("show-repository-settings", "", ready), item("remove-repository", "Ctrl+Backspace", verified)),
		group("branch", item("create-branch", "Ctrl+Shift+N", ready), item("rename-branch", "Ctrl+Shift+R", ready && !n.state.Selected.Refreshing && n.status.Head != "" && n.status.Branch != ""),
			item("compare-to-branch", "Ctrl+Shift+B", verified && n.status.Head != ""),
			item("squash-and-merge-branch", "Ctrl+Shift+H", verified && n.status.Head != "" && n.status.Operation == ""),
			item("merge-options", "Ctrl+Shift+M", ready), item("rebase-branch", "", ready), item("branch-upstream", "", ready), item("pull-options", "", ready), item("undo-commit", "", ready),
			item("compare-on-github", "Ctrl+Shift+C", branchPage != ""), item("branch-on-github", "Ctrl+Alt+B", branchPage != "")),
	}}
}
