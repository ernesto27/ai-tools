use std::fs;
use std::io::ErrorKind;
use std::path::Path;

use serde::Serialize;

/// Stage keys and the files Software Factory reads from the repository.
const PROMPT_FILES: [(&str, &str); 3] = [
    ("codeReview", "custom-prompts/code-review.md"),
    ("securityReview", "custom-prompts/security-review.md"),
    ("reviewChanges", "custom-prompts/review-changes.md"),
];

#[derive(Debug, PartialEq, Serialize)]
pub struct CustomPrompt {
    stage: &'static str,
    path: &'static str,
}

pub fn list(repository: &Path) -> Result<Vec<CustomPrompt>, String> {
    let mut prompts = Vec::new();
    for (stage, path) in PROMPT_FILES {
        match fs::metadata(repository.join(path)) {
            Ok(metadata) if !metadata.is_dir() => prompts.push(CustomPrompt { stage, path }),
            Ok(_) => {}
            Err(error) if error.kind() == ErrorKind::NotFound => {}
            Err(error) => return Err(format!("Could not inspect {path}: {error}")),
        }
    }
    Ok(prompts)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn stages(repository: &Path) -> Vec<&'static str> {
        list(repository)
            .unwrap()
            .into_iter()
            .map(|prompt| prompt.stage)
            .collect()
    }

    #[test]
    fn missing_folder_or_files_return_no_prompts() {
        let repo = tempfile::tempdir().unwrap();
        assert!(stages(repo.path()).is_empty());
        fs::create_dir(repo.path().join("custom-prompts")).unwrap();
        assert!(stages(repo.path()).is_empty());
    }

    #[test]
    fn lists_recognized_files_in_workflow_order() {
        let repo = tempfile::tempdir().unwrap();
        fs::create_dir(repo.path().join("custom-prompts")).unwrap();
        for (_, path) in PROMPT_FILES.iter().rev() {
            fs::write(repo.path().join(path), "Custom prompt").unwrap();
        }
        assert_eq!(
            serde_json::to_value(list(repo.path()).unwrap()).unwrap(),
            serde_json::json!([
                {"stage": "codeReview", "path": "custom-prompts/code-review.md"},
                {"stage": "securityReview", "path": "custom-prompts/security-review.md"},
                {"stage": "reviewChanges", "path": "custom-prompts/review-changes.md"}
            ])
        );
    }

    #[test]
    fn ignores_other_names_and_directories_but_keeps_empty_files() {
        let repo = tempfile::tempdir().unwrap();
        let folder = repo.path().join("custom-prompts");
        fs::create_dir_all(folder.join("review-changes.md")).unwrap();
        fs::write(folder.join("code_review.md"), "Ignored").unwrap();
        fs::write(folder.join("implementation.md"), "Ignored").unwrap();
        fs::write(folder.join("security-review.md"), "").unwrap();
        assert_eq!(stages(repo.path()), ["securityReview"]);
    }

    #[cfg(unix)]
    #[test]
    fn reports_other_filesystem_errors() {
        let repo = tempfile::tempdir().unwrap();
        fs::write(repo.path().join("custom-prompts"), "not a folder").unwrap();
        let error = list(repo.path()).unwrap_err();
        assert!(error.contains("custom-prompts/code-review.md"));
    }
}
